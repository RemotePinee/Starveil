package collect

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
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
	w := &Worker{queue: q, fetcher: f, repo: repo, log: log}
	for _, opt := range opts {
		opt(w)
	}
	return w
}

// Run 阻塞消费；ctx 取消后返回。
func (w *Worker) Run(ctx context.Context) {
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
		if w.queue.Paused() {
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
		w.handle(ctx, raw)
	}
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
func (w *Worker) handle(ctx context.Context, raw string) {
	job, ok := w.prepare(ctx, raw)
	if !ok {
		return
	}
	// 记录「正在采什么」：采集页的状态标签读它。
	// 放在 Queue 上是因为后台处理器只持有 Queue；defer 保证成功失败都会清，
	// 否则一次失败的采集会让状态永远停在「采集中」。
	w.queue.setCurrent(&CurrentJob{
		ID: job.ID, SourceID: job.SourceID, Pages: job.Pages, StartedAt: time.Now(),
	})
	defer w.queue.setCurrent(nil)
	imported, skipped, ferr := w.run(ctx, job)
	retry, dead := decideRetry(job.Attempts, ferr)
	w.record(ctx, job, imported, skipped, ferr, dead)
	if ferr == nil {
		w.log.Info("collect 完成", "id", job.ID, "job_id", job.JobID,
			"imported", imported, "attempts", job.Attempts)
		return
	}
	w.fail(ctx, job, ferr, retry, dead)
}

// prepare 解析任务、拿到 collect_job 行 id，并把本次 attempt 计入次数。
// 返回 false 表示任务原文已进死信，本次无需再执行。
func (w *Worker) prepare(ctx context.Context, raw string) (Job, bool) {
	job, err := DecodeJob(raw)
	if err != nil {
		w.log.Warn("collect 任务解析失败，进死信", "err", err)
		w.toDeadLetter(ctx, raw)
		return Job{}, false
	}
	w.openJob(ctx, &job)
	job.Attempts++
	return job, true
}

// fail 处理失败任务的去向：还有次数就重入队，否则进死信。
func (w *Worker) fail(ctx context.Context, job Job, ferr error, retry, dead bool) {
	if retry {
		w.log.Warn("collect 失败，重入队", "id", job.ID, "attempts", job.Attempts, "err", ferr)
		w.requeue(ctx, job)
		return
	}
	if dead {
		w.log.Error("collect 重试耗尽，进死信", "id", job.ID, "err", ferr)
		w.toDeadLetter(ctx, job.Encode())
	}
}

// requeue 重新入队。
//
// 走 persistCtx：重试记录不能因为进程正在关停而消失，但仍受 cmdTimeout 约束。
func (w *Worker) requeue(ctx context.Context, job Job) {
	retryCtx, cancel := persistCtx(ctx)
	defer cancel()
	if err := w.queue.EnqueueContext(retryCtx, job); err != nil {
		w.log.Error("collect 重入队失败，任务丢失", "id", job.ID, "err", err)
	}
}

// toDeadLetter 写死信；失败只记日志，任务原文已在上一条日志里可查。
func (w *Worker) toDeadLetter(ctx context.Context, raw string) {
	if err := w.queue.deadLetter(ctx, raw); err != nil {
		w.log.Error("collect 写死信失败", "err", err)
	}
}

// openJob 给本次采集拿到 collect_job 的行 id：第一次 attempt 建行，
// 之后随队列元素带回来的 id 直接复用（见 Job.JobID）。
func (w *Worker) openJob(ctx context.Context, job *Job) {
	if job.JobID > 0 {
		return
	}
	id, err := w.repo.CreateJob(ctx, job.SourceID, job.SourceURL, job.Pages)
	if err != nil {
		// 建行失败只影响历史展示，影片该入还得入：降级成日志，不中断采集
		w.log.Warn("collect 建任务记录失败", "id", job.ID, "err", err)
		return
	}
	job.JobID = id
}

// record 写"最近一次任务"快照与同一行任务的进度。
//
// FinishJob 落到 job.JobID 指定的那一行：重试期间状态保持 running，
// attempts 已经累加到这一行上，后台看到的是"这份采集第 2 次在跑"而不是多出一行。
func (w *Worker) record(ctx context.Context, job Job, imported, skipped int, ferr error, dead bool) {
	w.writeLast(ctx, job, imported, skipped, ferr)
	if job.JobID <= 0 {
		return
	}
	status := statusRunning
	errText := ""
	switch {
	case ferr == nil:
		status = statusDone
	case dead:
		status = statusFailed
		errText = ferr.Error()
	default:
		// 还有次数：状态留在 running，只有 attempts 往前走
		errText = ferr.Error()
	}
	if err := w.repo.FinishJob(ctx, job.JobID, imported, skipped, job.Attempts, status, errText); err != nil {
		// 关停时 ctx 已取消：写不进去是预期行为，不是缺陷；
		// 其它错误（连接断、SQL 错）必须留痕，否则历史表静默缺记录。
		if errors.Is(err, context.Canceled) {
			w.log.Debug("collect 关停中，任务记录未写入", "job_id", job.JobID)
			return
		}
		w.log.Warn("collect 更新任务记录失败", "job_id", job.JobID, "err", err)
	}
}

// writeLast 写后台"最近一次任务"的 JSON 快照。
func (w *Worker) writeLast(ctx context.Context, job Job, imported, skipped int, ferr error) {
	record := map[string]any{
		"id": job.ID, "source": job.SourceURL, "pages": job.Pages,
		"imported": imported, "skipped": skipped, "attempts": job.Attempts, "at": time.Now().Format(time.DateTime),
	}
	if ferr != nil {
		record["error"] = ferr.Error()
	}
	b, err := json.Marshal(record)
	if err != nil {
		// 值全是基础类型，正常不会发生；留痕以防将来有人塞进不可序列化的东西
		w.log.Warn("collect 序列化任务快照失败", "err", err)
		return
	}
	writeCtx, cancel := persistCtx(ctx)
	defer cancel()
	if _, err := w.queue.client.Do(writeCtx, "SET", LastKey, string(b)); err != nil {
		w.log.Warn("collect 写任务快照失败", "err", err)
	}
}

// shouldDeadLetter 判断第 attempts 次失败之后是否还要重试。
//
// 抽成纯函数是为了让次数边界（1/2/3/4）能被单测直接覆盖，
// 不必为了测一个 `>=` 去搭 Redis 与 MySQL。
func shouldDeadLetter(attempts int) bool { return attempts >= MaxAttempts }

// decideRetry 把失败后的去向收成一个判定：重入队，还是进死信。
//
// 抽出来是为了让 handle 保持线性：执行 → 记录 → 按判定落地；
// 重试与死信的次数边界只在上面的 shouldDeadLetter 一处判断。
func decideRetry(attempts int, err error) (retry, dead bool) {
	if err == nil {
		return false, false
	}
	dead = shouldDeadLetter(attempts)
	return !dead, dead
}

// run 抓取并写库，返回成功入库的影片数。
func (w *Worker) run(ctx context.Context, job Job) (imported, skipped int, err error) {
	// 指定了 ids 就是「只采这几部」，不走分页条件
	if len(job.IDs) > 0 {
		var items []SourceItem
		items, err = w.fetcher.FetchByIDs(ctx, job.SourceURL, job.APIType, job.IDs, job.Param)
		if err != nil {
			return 0, 0, err
		}
		imported, skipped, err = w.importList(ctx, job.SourceID, items)
		return imported, skipped, err
	}
	/*
	 * 从 PageFrom 开始翻（1 起，0 与 1 等价）。
	 *
	 * 采集中断后不用从头再来：队列日志里能看到采到第几页，
	 * 下一次从那里接着采即可，省得把前几百页重复写一遍库。
	 */
	from := job.PageFrom
	if from < 1 {
		from = 1
	}
	for page := from; page < from+pageCount(job); page++ {
		var items []SourceItem
		var pg SourcePage
		/*
		 * 四个条件一起传：页号、时段（h）、关键字（wd）、源附加参数。
		 * 之前只传了页号和时段，关键字与起始页在 Job 里躺着但没人用——
		 * 于是「按关键字采」搜得到却采不到，入队后照样从头全量翻。
		 */
		items, pg, err = w.fetcher.FetchPageWith(ctx, job.SourceURL, job.APIType, FetchQuery{
			Page:         page,
			RecentHours:  job.RecentHours,
			Keyword:      job.Keyword,
			SourceTypeID: job.SourceTypeID,
			Extra:        job.Param,
		})
		if err != nil {
			return imported, skipped, err
		}
		var added, pageSkipped int
		added, pageSkipped, err = w.importList(ctx, job.SourceID, items)
		imported += added
		skipped += pageSkipped
		if err != nil {
			return imported, skipped, err
		}
		if page >= pg.PageCount && pg.PageCount > 0 {
			break
		}
		/*
		 * 翻页间隔：对外部源站连续打请求会被限流，而运营看到只是"采得慢"。
		 * 放在 lastPage 判断之后——最后一页之后不必再等。
		 */
		if w.pageInterval > 0 && !w.sleep(ctx, w.pageInterval) {
			return imported, skipped, ctx.Err()
		}
	}
	if skipped > 0 {
		w.log.Warn("采集跳过未绑定分类的条目", "source_id", job.SourceID, "skipped", skipped)
	}
	return imported, skipped, nil
}

// importList 逐条转换并写库；单条脏数据与未绑定分类只跳过这一条，不整批失败。
func (w *Worker) importList(ctx context.Context, sourceID int, list []SourceItem) (added, skipped int, err error) {
	for _, item := range list {
		converted, cerr := Convert(item)
		if cerr != nil {
			continue // 单条脏数据跳过，不整批失败
		}
		serr := w.save(ctx, sourceID, converted)
		if serr == nil {
			added++
			continue
		}
		// 分类未绑定：按苹果 CMS 的做法拒收这一条，而不是猜个分类塞进去
		if !errors.Is(serr, errUnbound) {
			return added, skipped, serr
		}
		skipped++
	}
	return added, skipped, nil
}

// pageCount 返回本次要遍历的页数上限。
//
// Pages = 0 表示「采到源站没有下一页为止」：循环里靠源站回的 pagecount
// 提前 break（见 run），这里只给一个足够大的上界。
//
// 上界不是摆设：源站分了近万页，误点「采全部」会拉二十万条。
// 截断后运营可以在队列日志里看到实际采了多少页，再决定要不要接着采。
func pageCount(job Job) int {
	if job.Pages > 0 {
		return job.Pages
	}
	return MaxPagesPerJob
}

// maxPagesPerJob 是单次采集的页数硬上限（一页 20 条 ≈ 2 万条）。
//
// 不设上限的话「采全部」会跑满源站的近万页，一次跑几个小时、
// 把队列堵死，而运营通常只需要最近那一段。
const MaxPagesPerJob = 1000

// errUnbound 表示源分类没有绑定本地分类：按苹果 CMS 的做法整条跳过。
var errUnbound = errors.New("collect: 分类未绑定")

// save 写一条影片与它的剧集。
//
// 分类只认显式绑定（collect_bind）：苹果 CMS 也是 `bind["cjflag_tid"]`，
// 查不到就判为未绑定直接拒收；按 type_name 猜会让运营看到"采进来了但分类是错的"。
func (w *Worker) save(ctx context.Context, sourceID int, v ConvertedVod) error {
	categoryID, ok, err := w.repo.BoundCategory(ctx, sourceID, v.SourceTypeID)
	if err != nil {
		return err
	}
	if !ok {
		return errUnbound
	}
	/*
	 * SourceSiteID 必须带上：vod 的唯一键是 (source_site_id, source_vod_id)，
	 * 不传就是 0，于是 UpsertVod 里 `SourceSiteID > 0` 的去重判断永远不成立，
	 * 第二次采到同一部片直接 1062 Duplicate entry——整批采集因此重试到死信。
	 */
	vodID, err := w.repo.UpsertVod(ctx, mysql.VodUpsert{
		Name: v.Name, CategoryID: categoryID, Poster: v.Poster, Backdrop: v.Backdrop, Remarks: v.Remarks,
		Year: v.Year, Area: v.Area, Score: v.Score, Content: v.Content, Hits: v.Hits,
		SubName: v.SubName, Class: v.Class, Lang: v.Lang, Actor: v.Actor,
		Director: v.Director, Blurb: v.Blurb, IsFinished: v.IsFinished,
		PublishedAt: v.PublishedAt, SourceUpdatedAt: v.SourceUpdatedAt,
		SourceSiteID: sourceID, SourceVodID: v.SourceVodID,
	})
	if err != nil {
		return err
	}
	if len(v.PlaySources) == 0 {
		return w.repo.TouchVodUpdated(ctx, vodID)
	}
	return w.repo.ReplaceEpisodes(ctx, vodID, v.PlaySources)
}
