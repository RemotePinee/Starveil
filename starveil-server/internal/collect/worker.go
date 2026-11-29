package collect

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/redisx"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// Worker 消费队列。
type Worker struct {
	queue   *Queue
	fetcher *Fetcher
	repo    *mysql.CollectRepo
	log     *slog.Logger
	// id 是这个 worker 的稳定标识；在途注册成员名由它派生。
	id string
	// pageInterval 是翻页之间的等待，0 表示不等待。
	pageInterval time.Duration
	// retire 返回 true 时 worker 处理完手上这一条就退出。
	// 并发调小时靠它优雅减员，而不是 kill goroutine——后者会打断正在写的库。
	retire func() bool
}

// WorkerOption 调整 worker 行为。
type WorkerOption func(*Worker)

// WithPageInterval 设置翻页间隔；0 表示不等待。
func WithPageInterval(d time.Duration) WorkerOption {
	return func(w *Worker) {
		if d > 0 {
			w.pageInterval = d
		}
	}
}

// WithRetire 让 worker 在「该减员了」时主动退场。
//
// 退场发生在取任务之前，所以手上那条一定已经跑完。
// 不用 ctx 取消是因为那会把正在写的库一起打断：一次采集可能已经
// 跑了几百页，砍掉它等于白采，还会留下半套数据。
func WithRetire(f func() bool) WorkerOption {
	return func(w *Worker) {
		if f != nil {
			w.retire = f
		}
	}
}

// NewWorker 构造 worker。
func NewWorker(q *Queue, f *Fetcher, repo *mysql.CollectRepo, log *slog.Logger, opts ...WorkerOption) *Worker {
	w := &Worker{queue: q, fetcher: f, repo: repo, log: log, id: NewInflightToken("w")}
	for _, opt := range opts {
		opt(w)
	}
	return w
}

// Run 阻塞消费；ctx 取消后返回。
func (w *Worker) Run(ctx context.Context) { //nolint:cyclop,gocognit // 消费循环中 暂停判定→取任务→再判暂停→注册在途 的顺序不可拆，拆开会漏判暂停
	w.log.Info("collect worker 启动", "queue", QueueKey)
	for {
		if err := ctx.Err(); err != nil {
			w.log.Info("collect worker 退出", "reason", err)
			return
		}
		// 减员：手上前一条已经跑完，这里退出不会打断任何写入
		if w.retire != nil && w.retire() {
			w.log.Info("collect worker 退场（并发下调）")
			return
		}
		// 暂停时短暂轮询而不是阻塞 BRPOP：恢复后要能立刻继续，不用等满一个超时
		if w.queue.PausedRemote(ctx) {
			select {
			case <-ctx.Done():
				w.log.Info("collect worker 退出", "reason", ctx.Err())
				return
			case <-time.After(time.Second):
			}
			continue
		}
		raw, err := w.queue.blocking.BRPop(ctx, QueueKey, pollSeconds)
		if err != nil {
			if !w.recoverPoll(ctx, err) {
				return
			}
			continue
		}
		// 暂停可能发生在 BRPOP 等待期间：拿到任务后必须再判一次，
		// 命中就放回右端（保持原顺序），绝不直接开跑。
		if w.queue.PausedRemote(ctx) {
			if rerr := w.queue.Requeue(ctx, raw); rerr != nil {
				w.log.Warn("collect 任务回队失败", "err", rerr)
			}
			if !w.sleep(ctx, time.Second) {
				return
			}
			continue
		}
		lost := &atomic.Bool{}
		taskCtx, cancelTask := context.WithCancel(context.WithValue(ctx, inflightLostKey{}, lost))
		track, terr := w.trackInflight(taskCtx, cancelTask, lost)
		if terr != nil {
			cancelTask()
			// 注册失败不得 handle：闸门会以为没有在途而放行合并。
			w.log.Warn("collect 注册在途失败，任务回队", "err", terr)
			if rerr := w.queue.Requeue(ctx, raw); rerr != nil {
				w.log.Warn("collect 任务回队失败", "err", rerr)
			}
			if !w.sleep(ctx, time.Second) {
				return
			}
			continue
		}
		func() {
			defer track()
			w.handle(taskCtx, raw)
		}()
		cancelTask()
		if lost.Load() {
			// 心跳连续失败：已经中止 handle（断点由 handle 的 ctx.Err 分支保存）。
			// 不再回队，避免同一任务在两个 worker 上并行；闸门侧另有 DB running 检查兜底。
			w.log.Warn("collect 心跳连续失败，已中止任务并保留断点", "worker", w.id)
		}
	}
}

// trackInflight 注册在途并起心跳；返回的函数在 handle 结束（含 panic）后调用。
//
// 成员名每次唯一，回队后另一 worker 接手不会覆盖/误删对方心跳。
type inflightLostKey struct{}

func (w *Worker) trackInflight(ctx context.Context, cancel context.CancelFunc, lost *atomic.Bool) (func(), error) {
	token := NewInflightToken(w.id)
	if err := w.queue.InflightStart(token); err != nil {
		return nil, err
	}
	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(inflightHeartbeat)
		defer t.Stop()
		failures := 0
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				if err := w.queue.InflightBeat(token); err != nil {
					failures++
					w.log.Warn("collect 在途心跳失败", "err", err, "consecutive", failures)
					// 两次连续失败：成员马上会从 60s 窗口掉出去，闸门会误判无在途。
					// 立刻中止 handle（写库路径会看到 ctx 取消并保存断点）。
					if failures >= 2 {
						lost.Store(true)
						cancel()
						return
					}
					continue
				}
				failures = 0
			}
		}
	}()
	stopFn := func() {
		close(stop)
		w.queue.InflightEnd(ctx, token)
	}
	return stopFn, nil
}

// recoverPoll 处理取任务失败；返回 false 表示 worker 应当退出。
func (w *Worker) recoverPoll(ctx context.Context, err error) bool {
	// 关停会让阻塞读立刻返回，这不是故障，不要当取任务失败报警
	if ctxErr := ctx.Err(); ctxErr != nil {
		w.log.Info("collect worker 退出", "reason", ctxErr)
		return false
	}
	if errors.Is(err, redisx.ErrNil) {
		return true // 阻塞超时，正常轮询
	}
	w.log.Warn("collect 取任务失败", "err", err)
	return w.sleep(ctx, time.Second)
}

// sleep 是可被 ctx 打断的等待；返回 false 表示 ctx 已取消。
func (w *Worker) sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// handle 执行单个任务；失败按次数重试，超限进死信。
//
// 整次采集只在 collect_job 里占一行：任务行 id 随队列元素带回来，
// 重试时更新同一行、attempts 原地累加。原来"先 record 再重入队"的写法
// 会让同一份采集在历史里留下 attempts=1,2,3 三行，运营对不上是几次采集。
func (w *Worker) handle(ctx context.Context, raw string) { //nolint:cyclop,funlen // 基线遗留复杂度；拆分属业务重构，另排任务，本次不动业务逻辑
	job, ok := w.prepare(ctx, raw)
	if !ok {
		return
	}
	prog := newProgress(w, job)
	w.seedProgress(&job, prog)
	// 记录「正在采什么」：采集页的状态标签读它。
	w.queue.setCurrent(&CurrentJob{
		ID: job.ID, SourceID: job.SourceID, Pages: prog.totalPages, StartedAt: time.Now(),
		SplitMode: job.SplitMode,
	})
	defer w.queue.setCurrent(nil)

	if job.PageFrom > 1 {
		prog.event("info", fmt.Sprintf("断点续采开始：id=%s 从第 %d 页继续（已累计新增 %d 部 · 更新 %d 部）",
			job.ID, job.PageFrom, prog.added, prog.updated))
	} else {
		prog.event("info", "任务开始：id="+job.ID)
	}
	ferr := w.run(ctx, job, prog)
	imported, updated, skipped := prog.totals()
	// 后台点了「停止当前任务」：不重试、不进死信，落成 canceled 并保存断点（覆盖同源旧断点）
	if errors.Is(ferr, errCanceled) {
		prog.event("warn", fmt.Sprintf("任务已取消（后台手动停止，新增 %d 部 · 更新 %d 部，断点第 %d 页）",
			imported, updated, prog.nextPage))
		if err := w.repo.FinishJob(ctx, job.JobID, mysql.CollectJobOutcome{
			Imported: imported, Updated: updated, Skipped: skipped, Attempts: job.Attempts,
			Status: "canceled", ErrText: "后台手动停止",
		}); err != nil {
			w.log.Warn("标记取消失败", "id", job.ID, "err", err)
		}
		if len(job.IDs) == 0 {
			_ = w.repo.SaveCheckpoint(ctx, job.SourceID, job.JobID)
		}
		w.queue.ClearCancel(job.JobID)
		w.log.Info("collect 已取消", "id", job.ID, "job_id", job.JobID,
			"imported", imported, "updated", updated, "next_page", prog.nextPage)
		return
	}
	// 服务本身重启或关闭导致的中断：收尾为中断并保存断点，不把关闭信号当源站故障或塞进死信。
	// 心跳连续失败也会走到这里（闸门侧用 DB running 兜底），文案要能让运营直接断点续采。
	if ctx.Err() != nil {
		reason := "服务重启中断，可点击断点续采继续"
		if flag, ok := ctx.Value(inflightLostKey{}).(*atomic.Bool); ok && flag != nil && flag.Load() {
			reason = "采集心跳丢失，已中止；断点已保留，可在采集页断点续采"
		}
		pCtx, cancel := persistCtx(ctx)
		defer cancel()
		prog.event("warn", fmt.Sprintf("服务重启或关闭，任务中断（新增 %d 部 · 更新 %d 部，断点第 %d 页）",
			imported, updated, prog.nextPage))
		if err := w.repo.FinishJob(pCtx, job.JobID, mysql.CollectJobOutcome{
			Imported: imported, Updated: updated, Skipped: skipped, Attempts: job.Attempts,
			Status: statusFailed, ErrText: reason,
		}); err != nil {
			w.log.Warn("标记服务中断失败", "id", job.ID, "err", err)
		}
		if len(job.IDs) == 0 {
			_ = w.repo.SaveCheckpoint(pCtx, job.SourceID, job.JobID)
		}
		return
	}
	retry, dead := decideRetry(job.Attempts, ferr)
	outcome := mysql.CollectJobOutcome{
		Imported: imported, Updated: updated, Skipped: skipped, Attempts: job.Attempts, Status: statusRunning,
	}
	if ferr == nil {
		outcome.Status = statusDone
	} else {
		outcome.ErrText = ferr.Error()
		if dead {
			outcome.Status = statusFailed
		}
	}
	w.record(ctx, job, outcome, ferr)
	if ferr == nil {
		if err := w.repo.ClearCheckpoint(ctx, job.SourceID, job.JobID); err != nil {
			w.log.Warn("清理已完成任务断点失败", "job_id", job.JobID, "err", err)
		}
		prog.event("info", fmt.Sprintf("任务完成：新增 %d 部，更新 %d 部，跳过 %d 部", imported, updated, skipped))
		w.log.Info("collect 完成", "id", job.ID, "job_id", job.JobID,
			"imported", imported, "updated", updated, "attempts", job.Attempts)
		return
	}
	prog.event("error", fmt.Sprintf("%s（断点留在第 %d 页）", ferr.Error(), prog.nextPage))
	if dead && len(job.IDs) == 0 {
		_ = w.repo.SaveCheckpoint(ctx, job.SourceID, job.JobID)
	}
	if retry {
		// 自动重试也从断点页继续，避免第 7000 页抖动又从第 1 页重扫一遍
		job.PageFrom = max(prog.nextPage, 1)
	}
	w.fail(ctx, job, ferr, retry, dead)
}

// run 抓取并写库，进度与累计部数通过 prog 实时落库。
func (w *Worker) run(ctx context.Context, job Job, prog *progress) error {
	// 指定了 ids 就是「只采这几部」，不走分页条件
	if len(job.IDs) > 0 {
		items, err := w.fetcher.FetchByIDs(ctx, job.SourceURL, job.APIType, job.IDs, job.Param)
		if err != nil {
			return err
		}
		added, updated, skipped, err := w.importList(ctx, job.SourceID, items, prog)
		prog.addPage(added, updated, skipped, 2)
		prog.event("info", fmt.Sprintf("指定 %d 部完成：新增 %d 部，更新 %d 部，跳过 %d 部",
			len(job.IDs), added, updated, skipped))
		return err
	}
	from := max(job.PageFrom, 1)
	endPage := jobEndPage(job, from)
	// 聚合源的 pagecount 经常按总条数算，末尾很多页实际返回 0 条；连续空 3 页提前结束
	emptyStreak := 0
	for page := from; page <= endPage; page++ {
		items, pg, err := w.fetcher.FetchPageWith(ctx, job.SourceURL, job.APIType, FetchQuery{
			Page:         page,
			RecentHours:  job.RecentHours,
			Keyword:      job.Keyword,
			SourceTypeID: job.SourceTypeID,
			Extra:        job.Param,
		})
		if err != nil {
			return err
		}
		if len(items) == 0 {
			emptyStreak++
		} else {
			emptyStreak = 0
		}
		added, updated, pageSkipped, err := w.importList(ctx, job.SourceID, items, prog)
		if err != nil {
			return err
		}
		if pg.PageCount > 0 && prog.totalPages == 0 {
			prog.setPages(pageTarget(job, pg.PageCount))
		}
		prog.addPage(added, updated, pageSkipped, page+1)
		totalAdded, totalUpdated, _ := prog.totals()
		prog.event("info", formatPageLog(page, prog.totalPages, added, updated, pageSkipped, totalAdded, totalUpdated))
		if prog.canceled() {
			return errCanceled
		}
		if (page >= pg.PageCount && pg.PageCount > 0) || emptyStreak >= 3 {
			break
		}
		if w.pageInterval > 0 && !w.sleep(ctx, w.pageInterval) {
			return ctx.Err()
		}
	}
	return nil
}

// MaxPagesPerJob 是单次采集的页数硬上限。
const MaxPagesPerJob = 40000

// errUnbound 表示源分类没有绑定本地分类：按苹果 CMS 的做法整条跳过。
var errUnbound = errors.New("collect: 分类未绑定")

// save 写一条影片与它的剧集，返回是否为首次新增。
func (w *Worker) save(ctx context.Context, sourceID int, v ConvertedVod) (bool, error) {
	categoryID, ok, err := w.repo.BoundCategory(ctx, sourceID, v.SourceTypeID)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, errUnbound
	}
	/*
	 * SourceSiteID 必须带上：它是 vod_source 的源键前缀，也是匹配时判断
	 * 「同源重复（别名）还是跨源（挂线路）」的依据。不传会被当成手工片，
	 * 既不会挂线路，也不会进候选。
	 */
	_, created, err := w.repo.SaveVod(ctx, mysql.VodUpsert{
		Name: v.Name, CategoryID: categoryID, Poster: v.Poster, Backdrop: v.Backdrop, Remarks: v.Remarks,
		Year: v.Year, Area: v.Area, Score: v.Score, Content: v.Content, Hits: v.Hits,
		SubName: v.SubName, Class: v.Class, Lang: v.Lang, Actor: v.Actor,
		Director: v.Director, Blurb: v.Blurb, IsFinished: v.IsFinished,
		PublishedAt: v.PublishedAt, SourceUpdatedAt: v.SourceUpdatedAt,
		SourceSiteID: sourceID, SourceVodID: v.SourceVodID,
	}, v.PlaySources)
	return created, err
}
