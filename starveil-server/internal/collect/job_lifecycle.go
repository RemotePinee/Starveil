package collect

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 任务状态落库与失败流转：初始化 collect_job、续采断点恢复、重试重入队、死信与快照写入。

func (w *Worker) seedProgress(job *Job, prog *progress) {
	if job.JobID <= 0 {
		return
	}
	if job.Attempts <= 1 && job.PageFrom <= 1 {
		return
	}
	snap, err := w.repo.StartJob(context.Background(), job.JobID)
	if err != nil {
		w.log.Warn("读取续采断点失败，按入队页码继续", "job_id", job.JobID, "err", err)
		return
	}
	prog.seed(snap)
	if snap.NextPage > job.PageFrom {
		job.PageFrom = snap.NextPage
	}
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

// requeue 重新入队。走 persistCtx：重试记录不能因为进程正在关停而消失，但仍受 cmdTimeout 约束。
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
	idsJSON := ""
	if len(job.IDs) > 0 {
		if b, err := json.Marshal(job.IDs); err == nil {
			idsJSON = string(b)
		}
	}
	limit := job.PageLimit
	if limit == 0 && job.Pages > 0 {
		limit = job.Pages
	}
	id, err := w.repo.CreateJob(ctx, mysql.CollectJobSpec{
		SourceID:     job.SourceID,
		SourceURL:    job.SourceURL,
		PageFrom:     max(job.OrigFrom, max(job.PageFrom, 1)),
		PageLimit:    limit,
		Pages:        job.Pages,
		RecentHours:  job.RecentHours,
		Keyword:      job.Keyword,
		SourceTypeID: job.SourceTypeID,
		APIType:      job.APIType,
		CollectParam: job.Param,
		IDsJSON:      idsJSON,
	})
	if err != nil {
		w.log.Warn("collect 建任务记录失败", "id", job.ID, "err", err)
		return
	}
	job.JobID = id
}

// record 写"最近一次任务"快照与同一行任务的进度。
func (w *Worker) record(ctx context.Context, job Job, in mysql.CollectJobOutcome, ferr error) {
	w.writeLast(ctx, job, in.Imported, in.Updated, in.Skipped, ferr)
	if job.JobID <= 0 {
		return
	}
	if err := w.repo.FinishJob(ctx, job.JobID, in); err != nil {
		if errors.Is(err, context.Canceled) {
			w.log.Debug("collect 关停中，任务记录未写入", "job_id", job.JobID)
			return
		}
		w.log.Warn("collect 更新任务记录失败", "job_id", job.JobID, "err", err)
	}
}

func (w *Worker) writeLast(ctx context.Context, job Job, imported, updated, skipped int, ferr error) {
	record := map[string]any{
		"id": job.ID, "source": job.SourceURL, "pages": job.Pages,
		"imported": imported, "updated": updated, "skipped": skipped,
		"attempts": job.Attempts, "at": time.Now().Format(time.DateTime),
	}
	if ferr != nil {
		record["error"] = ferr.Error()
	}
	b, err := json.Marshal(record)
	if err != nil {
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
func shouldDeadLetter(attempts int) bool { return attempts >= MaxAttempts }

// decideRetry 把失败后的去向收成一个判定：重入队，还是进死信。
func decideRetry(attempts int, err error) (retry, dead bool) {
	if err == nil {
		return false, false
	}
	dead = shouldDeadLetter(attempts)
	return !dead, dead
}
