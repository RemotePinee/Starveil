package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// 采集页的"管得住 + 状态对齐"三个接口。
//
// 为什么单独一个文件：admin_collect.go 已经到了行数上限，而这三个接口是同一件事
// （当前任务 / 停止 / 日志），读起来应该在一起。
//
// 状态来源的唯一性：任务状态与进度只读 collect_job（worker 每页回写），
// Redis 只贡献"队列里排了几个""是否暂停"。原来页面读的是 Redis 快照
// `collect:last`（任务结束时才写），运行期间永远是上一次的结果。

// Current 返回当前任务与队列快照：{job, queued, dead, paused}。
func (h *AdminCollect) Current(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.OK(w, map[string]any{"enabled": false})
		return
	}
	st, err := h.queue.Status(r.Context())
	if err != nil {
		failInternal(w, r, "采集队列状态查询失败", err)
		return
	}
	job, err := h.svc.RunningJob(r.Context())
	if err != nil {
		failInternal(w, r, "查询运行中任务失败", err)
		return
	}
	transport.OK(w, map[string]any{
		"enabled": true,
		"queued":  st.Queued,
		"dead":    st.Dead,
		"paused":  st.Paused,
		// job 为 null 表示当前没有任务在跑（队列里可能还有排队项）
		"job": job,
	})
}

// Active 列出所有运行中的任务：后台日志标签按任务切换数据源。
func (h *AdminCollect) Active(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.OK(w, map[string]any{"enabled": false, "jobs": []any{}})
		return
	}
	jobs, err := h.svc.RunningJobs(r.Context(), 16)
	if err != nil {
		failInternal(w, r, "查询运行中任务失败", err)
		return
	}
	if jobs == nil {
		jobs = []mysql.CollectJobRow{}
	}
	transport.OK(w, map[string]any{"enabled": true, "count": len(jobs), "jobs": jobs})
}

// CancelQueue 停止当前任务：POST {job_id}（省略则取库里那一条 running）。
//
// 只写控制信号，不改任务状态——状态由 worker 在下一页边界优雅退出时落成 canceled，
// 这样"页面显示已停止"与"数据库里的终态"永远出自同一次写入，不会出现
// 页面说停了、库里还是 running 的两套事实。
func (h *AdminCollect) CancelQueue(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "未配置 REDIS_ADDR")
		return
	}
	var in struct {
		JobID int64 `json:"job_id"`
	}
	// 允许空 body：不带 job_id 就停"库里那条 running"
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil {
		in.JobID = 0
	}

	jobID := in.JobID
	if jobID <= 0 {
		job, err := h.svc.RunningJob(r.Context())
		if err != nil {
			failInternal(w, r, "查询运行中任务失败", err)
			return
		}
		if job == nil {
			transport.FailMsg(w, apierr.ParamInvalid, "当前没有正在执行的采集任务")
			return
		}
		jobID = job.ID
	}
	if err := h.queue.RequestCancel(jobID); err != nil {
		failInternal(w, r, "写入取消信号失败", err)
		return
	}
	// 排队中的同一次采集也一并撤掉，否则停完立刻又从队列里拉起来。
	if n, err := h.queue.Clear(r.Context(), false); err == nil && n > 0 {
		transport.OKMsg(w, "已请求停止当前任务，并清空排队项", map[string]any{"job_id": jobID, "cleared": n})
		return
	}
	transport.OKMsg(w, "已请求停止当前任务（最多等当前这一页处理完）", map[string]any{"job_id": jobID})
}

// JobLogs 返回任务日志：GET ?job_id=&limit=（省略则优先取运行中的任务，没有则取最近一条历史任务）。
func (h *AdminCollect) JobLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	jobID, _ := strconv.ParseInt(q.Get("job_id"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	if jobID <= 0 {
		job, err := h.svc.RunningJob(r.Context())
		if err != nil {
			failInternal(w, r, "查询运行中任务失败", err)
			return
		}
		if job != nil {
			jobID = job.ID
		} else if jobs, err := h.svc.Jobs(r.Context(), 1, 0); err == nil && len(jobs) > 0 {
			jobID = jobs[0].ID
		} else {
			transport.OK(w, map[string]any{"job_id": 0, "list": []any{}})
			return
		}
	}
	list, err := h.svc.JobLogs(r.Context(), jobID, limit)
	if err != nil {
		failInternal(w, r, "读取采集日志失败", err)
		return
	}
	transport.OK(w, map[string]any{"job_id": jobID, "list": list})
}

// latestLast 以 MySQL collect_job 最新一行作"最近一次任务"唯一真相，
// 仅在库里尚无记录时才回退 Redis 的旧快照，避免运行期间页面一直顶着上一次的报错。
func (h *AdminCollect) latestLast(ctx context.Context, rawRedis string) map[string]any {
	if jobs, err := h.svc.Jobs(ctx, 1, 0); err == nil && len(jobs) > 0 {
		j := jobs[0]
		at := j.FinishedAt
		if at == "" {
			at = j.HeartbeatAt
		}
		if at == "" {
			at = j.StartedAt
		}
		out := map[string]any{
			"id":         fmt.Sprintf("#%d", j.ID),
			"job_id":     j.ID,
			"source_id":  j.SourceID,
			"source":     j.SourceURL,
			"pages":      j.Pages,
			"pages_done": j.PagesDone,
			"next_page":  j.NextPage,
			"imported":   j.Imported,
			"updated":    j.Updated,
			"skipped":    j.Skipped,
			"attempts":   j.Attempts,
			"at":         at,
			"status":     j.Status,
		}
		if j.Error != "" {
			out["error"] = j.Error
		}
		return out
	}
	var last map[string]any
	if rawRedis != "" {
		_ = json.Unmarshal([]byte(rawRedis), &last)
	}
	return last
}

// ResumeJob 从断点页继续采集：POST {job_id}（也可只传 source_id，自动匹配该源活跃断点）。
func (h *AdminCollect) ResumeJob(w http.ResponseWriter, r *http.Request) { //nolint:funlen // 恢复任务的校验顺序不可拆
	if h.queue == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "未配置 REDIS_ADDR")
		return
	}
	var in struct {
		JobID    int64 `json:"job_id"`
		SourceID int   `json:"source_id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	jobID := in.JobID
	if jobID <= 0 && in.SourceID > 0 {
		if cps, err := h.svc.Checkpoints(r.Context()); err == nil {
			for _, cp := range cps {
				if cp.SourceID == in.SourceID {
					jobID = cp.JobID
					break
				}
			}
		}
	}
	row, err := h.svc.ClaimResumeJob(r.Context(), jobID)
	if err != nil {
		failValidateOrInternal(w, r, "断点续采失败", err)
		return
	}
	var ids []int
	if row.IDsJSON != "" {
		_ = json.Unmarshal([]byte(row.IDsJSON), &ids)
	}
	from := max(row.NextPage, max(row.PageFrom, 1))
	job := collect.Job{
		ID:           fmt.Sprintf("r%d-%s", row.ID, time.Now().Format("150405")),
		JobID:        row.ID,
		SourceID:     row.SourceID,
		SourceURL:    row.SourceURL,
		APIType:      row.APIType,
		Param:        row.CollectParam,
		RecentHours:  row.RecentHours,
		Keyword:      row.Keyword,
		SourceTypeID: row.SourceTypeID,
		OrigFrom:     max(row.PageFrom, 1),
		PageLimit:    row.PageLimit,
		PageFrom:     from,
		Pages:        row.Pages,
		IDs:          ids,
		EnqueuedAt:   time.Now(),
	}
	if err := h.queue.Enqueue(job); err != nil {
		_ = h.svc.RevertQueuedJob(r.Context(), row.ID, "failed", "重新入队失败，可再次尝试断点续采")
		failInternal(w, r, "断点续采入队失败", err)
		return
	}
	_ = h.svc.LogJob(r.Context(), row.ID, "info",
		fmt.Sprintf("发起断点续采：从第 %d 页继续（此前已完成 %d 页，新增 %d 部，更新 %d 部）",
			from, row.PagesDone, row.Imported, row.Updated))
	transport.OKMsg(w, fmt.Sprintf("已加入队列，将从第 %d 页继续采集", from), map[string]any{
		"job_id":    row.ID,
		"next_page": from,
	})
}

// ClearQueue 清空队列：body {"dead": true} 清死信，否则清待采（同步收尾库里 queued 行）。
func (h *AdminCollect) ClearQueue(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "未配置 REDIS_ADDR")
		return
	}
	var in struct {
		Dead bool `json:"dead"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	dead := in.Dead
	n, err := h.queue.Clear(r.Context(), dead)
	if err != nil {
		failInternal(w, r, "清空队列失败", err)
		return
	}
	if !dead {
		_ = h.svc.CancelQueuedJobs(r.Context())
	}
	msg := fmt.Sprintf("已清空 %d 个待采任务", n)
	if dead {
		msg = fmt.Sprintf("已清空 %d 条死信", n)
	}
	transport.OKMsg(w, msg, map[string]int{"cleared": n})
}
