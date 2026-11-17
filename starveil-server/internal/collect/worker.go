package collect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/redisx"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

const (
	// cmdTimeout 是单条普通命令（入队、状态查询、写快照）的上限。
	// 没有它，Redis 半开时 HTTP 侧的状态查询会把后台页面一起拖住。
	cmdTimeout = 5 * time.Second
	// pollSeconds 是一次 BRPOP 的阻塞时长：够长以免空转，够短以免关停迟钝。
	pollSeconds = 5
	// passwordEnv 是 Redis 认证口令的环境变量名。
	//
	// 生产 Redis 常带 requirepass，而配置结构体（internal/platform/config）
	// 不在本次改动范围内，所以口令在这里从环境读一次即可。
	passwordEnv = "REDIS_PASSWORD"
)

// 任务历史的状态取值；与后台任务列表同一套字符串。
const (
	statusRunning = "running"
	statusDone    = "done"
	statusDead    = "dead"
)

// Queue 是 Redis 列表队列的薄封装。
type Queue struct {
	// client 用于普通命令（入队、状态查询）
	client *redisx.Client
	// blocking 专供 worker 的 BRPOP：阻塞命令会占住连接，不能与普通命令共用。
	// 两条连接是刻意的：共用一条时，BRPOP 阻塞的几秒里后台"刷新状态"要排在
	// 它的锁后面，表现为采集页转圈。
	blocking *redisx.Client
	log      *slog.Logger
}

// NewQueue 连接 Redis。addr 为空时应由调用方跳过，这里不兜底。
func NewQueue(addr string, log *slog.Logger) (*Queue, error) {
	password := os.Getenv(passwordEnv)
	client, err := redisx.DialAuth(addr, cmdTimeout, password)
	if err != nil {
		return nil, err
	}
	// 探活用的 ctx 自带超时：NewQueue 由 main 在启动阶段调用，没有上游 ctx 可借
	pingCtx, cancel := context.WithTimeout(context.Background(), cmdTimeout)
	defer cancel()
	if err := client.Ping(pingCtx); err != nil {
		// 探活失败就把这条连接关掉：留着它只会在第一次 Do 时再报一次同样的错
		_ = client.Close()
		return nil, fmt.Errorf("collect: Redis 不可用: %w", err)
	}
	blocking, err := redisx.DialAuth(addr, cmdTimeout, password)
	if err != nil {
		if cerr := client.Close(); cerr != nil {
			log.Warn("collect 关闭 Redis 连接失败", "err", cerr)
		}
		return nil, err
	}
	return &Queue{client: client, blocking: blocking, log: log}, nil
}

// Close 关闭两条连接。
func (q *Queue) Close() error {
	return errors.Join(q.blocking.Close(), q.client.Close())
}

// Enqueue 入队。
//
// 为什么不带 ctx：HTTP 侧（handlers）按现有签名调用，改签名会牵动别的模块；
// 内部自带 cmdTimeout，不会无限阻塞。
func (q *Queue) Enqueue(j Job) error {
	return q.EnqueueContext(context.Background(), j)
}

// EnqueueContext 入队，遵守调用方的 ctx。
func (q *Queue) EnqueueContext(ctx context.Context, j Job) error {
	cmdCtx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()
	if _, err := q.client.LPush(cmdCtx, QueueKey, j.Encode()); err != nil {
		return fmt.Errorf("collect: 入队失败: %w", err)
	}
	return nil
}

// persistCtx 返回一个"关停后仍能写完"的 ctx。
//
// 任务的重试与死信记录不能因为进程正在关停而消失（那样一次采集就静默丢了），
// 但也不需要无限等，仍受 cmdTimeout 约束。
func persistCtx(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), cmdTimeout)
}

// deadLetter 把任务原文投进死信列表。
func (q *Queue) deadLetter(ctx context.Context, raw string) error {
	writeCtx, cancel := persistCtx(ctx)
	defer cancel()
	if _, err := q.client.LPush(writeCtx, DeadKey, raw); err != nil {
		return fmt.Errorf("collect: 写死信失败: %w", err)
	}
	return nil
}

// Status 返回队列状态。走 client 连接，不与 worker 的 BRPOP 抢同一条连接。
func (q *Queue) Status(ctx context.Context) (Status, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, cmdTimeout)
	defer cancel()
	queued, err := q.client.LLen(cmdCtx, QueueKey)
	if err != nil {
		return Status{}, fmt.Errorf("collect: 读取队列长度失败: %w", err)
	}
	dead, err := q.client.LLen(cmdCtx, DeadKey)
	if err != nil {
		return Status{}, fmt.Errorf("collect: 读取死信长度失败: %w", err)
	}
	last := ""
	if out, gerr := q.client.Do(cmdCtx, "GET", LastKey); gerr == nil {
		// ErrNil（还没跑过任何任务）不是错误，取不到就当空串；
		// 类型断言失败同理，快照内容是后台展示用的，不值当为此报错。
		last, _ = out.(string)
	}
	return Status{Queued: queued, Dead: dead, Last: last, Updated: time.Now()}, nil
}

// Worker 消费队列。
type Worker struct {
	queue   *Queue
	fetcher *Fetcher
	repo    *mysql.CollectRepo
	log     *slog.Logger
}

// NewWorker 构造 worker。
func NewWorker(q *Queue, f *Fetcher, repo *mysql.CollectRepo, log *slog.Logger) *Worker {
	return &Worker{queue: q, fetcher: f, repo: repo, log: log}
}

// Run 阻塞消费；ctx 取消后返回。
func (w *Worker) Run(ctx context.Context) {
	w.log.Info("collect worker 启动", "queue", QueueKey)
	for {
		if err := ctx.Err(); err != nil {
			w.log.Info("collect worker 退出", "reason", err)
			return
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
		status = statusDead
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
	for page := 1; page <= pageCount(job); page++ {
		var items []SourceItem
		var pg SourcePage
		items, pg, err = w.fetcher.FetchPageWith(ctx, job.SourceURL, job.APIType, page, job.RecentHours, job.Param)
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
	}
	if skipped > 0 {
		w.log.Warn("采集跳过未绑定分类的条目", "source_id", job.SourceID, "skipped", skipped)
	}
	return imported, skipped, nil
}

// importList 逐条转换并写库；单条脏数据与未绑定分类只跳过这一条，不整批失败。
func (w *Worker) importList(ctx context.Context, sourceID int, list []SourceItem) (added, skipped int, err error) {
	for _, item := range list {
		converted, _, cerr := Convert(item)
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

// pageCount 归一化页数：未配置或非法值按 1 页处理。
func pageCount(job Job) int {
	if job.Pages > 0 {
		return job.Pages
	}
	return 1
}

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
	vodID, err := w.repo.UpsertVod(ctx, mysql.VodUpsert{
		Name: v.Name, CategoryID: categoryID, Poster: v.Poster, Remarks: v.Remarks,
		Year: v.Year, Area: v.Area, Score: v.Score, Content: v.Content, Hits: v.Hits,
		SourceVodID: v.SourceVodID,
	})
	if err != nil {
		return err
	}
	if len(v.PlaySources) == 0 {
		return w.repo.TouchVodUpdated(ctx, vodID)
	}
	return w.repo.ReplaceEpisodes(ctx, vodID, v.PlaySources)
}
