package collect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/redisx"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// Queue 是 Redis 列表队列的薄封装。
type Queue struct {
	// client 用于普通命令（入队、状态查询）
	client *redisx.Client
	// blocking 专供 worker 的 BRPOP：阻塞命令会占住连接，不能与普通命令共用
	blocking *redisx.Client
	log      *slog.Logger
}

// NewQueue 连接 Redis。
func NewQueue(addr string, log *slog.Logger) (*Queue, error) {
	client, err := redisx.Dial(addr, 5*time.Second)
	if err != nil {
		return nil, err
	}
	if err := client.Ping(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("collect: Redis 不可用: %w", err)
	}
	blocking, err := redisx.Dial(addr, 5*time.Second)
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	return &Queue{client: client, blocking: blocking, log: log}, nil
}

// Close 关闭连接。
func (q *Queue) Close() error {
	_ = q.blocking.Close()
	return q.client.Close()
}

// Enqueue 入队。
func (q *Queue) Enqueue(j Job) error {
	if _, err := q.client.LPush(QueueKey, j.Encode()); err != nil {
		return fmt.Errorf("collect: 入队失败: %w", err)
	}
	return nil
}

// Status 返回队列状态。
func (q *Queue) Status(ctx context.Context) (Status, error) {
	queued, err := q.client.LLen(QueueKey)
	if err != nil {
		return Status{}, fmt.Errorf("collect: 读取队列长度失败: %w", err)
	}
	dead, err := q.client.LLen(DeadKey)
	if err != nil {
		return Status{}, fmt.Errorf("collect: 读取死信长度失败: %w", err)
	}
	last := ""
	if out, gerr := q.client.Do("GET", LastKey); gerr == nil {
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
		if ctx.Err() != nil {
			w.log.Info("collect worker 退出")
			return
		}
		raw, err := w.queue.blocking.BRPop(QueueKey, 5)
		if err != nil {
			if errors.Is(err, redisx.ErrNil) {
				continue // 超时，正常轮询
			}
			w.log.Warn("collect 取任务失败", "err", err)
			time.Sleep(time.Second)
			continue
		}
		w.handle(ctx, raw)
	}
}

// handle 执行单个任务；失败按次数重试，超限进死信。
func (w *Worker) handle(ctx context.Context, raw string) {
	job, err := DecodeJob(raw)
	if err != nil {
		w.log.Warn("collect 任务解析失败，进死信", "err", err)
		_, _ = w.queue.client.LPush(DeadKey, raw)
		return
	}

	imported, ferr := w.run(ctx, job)
	job.Attempts++
	w.record(job, imported, ferr)
	if ferr == nil {
		w.log.Info("collect 完成", "id", job.ID, "imported", imported)
		return
	}
	if job.Attempts >= MaxAttempts {
		w.log.Error("collect 重试耗尽，进死信", "id", job.ID, "err", ferr)
		_, _ = w.queue.client.LPush(DeadKey, job.Encode())
		return
	}
	w.log.Warn("collect 失败，重入队", "id", job.ID, "attempts", job.Attempts, "err", ferr)
	_ = w.queue.Enqueue(job)
}

// record 写最近任务快照与历史表。
func (w *Worker) record(job Job, imported int, ferr error) {
	record := map[string]any{
		"id": job.ID, "source": job.SourceURL, "pages": job.Pages,
		"imported": imported, "attempts": job.Attempts, "at": time.Now().Format(time.DateTime),
	}
	if ferr != nil {
		record["error"] = ferr.Error()
	}
	if b, err := json.Marshal(record); err == nil {
		_, _ = w.queue.client.Do("SET", LastKey, string(b))
	}
	if job.ID == "" {
		return
	}
	status := "done"
	errText := ""
	if ferr != nil {
		status = "failed"
		errText = ferr.Error()
	}
	if jobID, err := w.repo.CreateJob(context.Background(), job.SourceID, job.SourceURL, job.Pages); err == nil {
		_ = w.repo.FinishJob(context.Background(), jobID, imported, job.Attempts, status, errText)
	}
}

// run 抓取并写库，返回成功入库的影片数。
func (w *Worker) run(ctx context.Context, job Job) (int, error) {
	pages := job.Pages
	if pages <= 0 {
		pages = 1
	}
	imported := 0
	skipped := 0
	for page := 1; page <= pages; page++ {
		resp, err := w.fetcher.FetchPage(ctx, job.SourceURL, page)
		if err != nil {
			return imported, err
		}
		for _, item := range resp.List {
			converted, _, cerr := Convert(item)
			if cerr != nil {
				continue // 单条脏数据跳过，不整批失败
			}
			// 分类未绑定：按苹果 CMS 的做法拒收这一条，而不是猜个分类塞进去
			if err := w.save(ctx, job.SourceID, converted); err != nil {
				if errors.Is(err, errUnbound) {
					skipped++
					continue
				}
				return imported, err
			}
			imported++
		}
		if page >= resp.PageCount && resp.PageCount > 0 {
			break
		}
	}
	if skipped > 0 {
		w.log.Warn("采集跳过未绑定分类的条目", "source_id", job.SourceID, "skipped", skipped)
	}
	return imported, nil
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
