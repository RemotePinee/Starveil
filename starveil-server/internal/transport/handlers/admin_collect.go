package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminCollect 是采集队列与采集源的后台接口。
type AdminCollect struct {
	queue *collect.Queue
	repo  *mysql.AdminOpsRepo
}

// NewAdminCollect 构造处理器；queue 为 nil 表示未配置 Redis。
func NewAdminCollect(q *collect.Queue, repo *mysql.AdminOpsRepo) *AdminCollect {
	return &AdminCollect{queue: q, repo: repo}
}

// Status 返回队列状态。
func (h *AdminCollect) Status(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.OK(w, map[string]any{"enabled": false})
		return
	}
	st, err := h.queue.Status(r.Context())
	if err != nil {
		failInternal(w, r, "采集队列状态查询失败", err)
		return
	}
	var last map[string]any
	if st.Last != "" {
		_ = json.Unmarshal([]byte(st.Last), &last)
	}
	transport.OK(w, map[string]any{
		"enabled": true, "queued": st.Queued, "dead": st.Dead, "last": last,
	})
}

// Enqueue 入队一次采集：{source_url, pages}。
func (h *AdminCollect) Enqueue(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "未配置 REDIS_ADDR")
		return
	}
	var in struct {
		SourceID  int    `json:"source_id"`
		SourceURL string `json:"source_url"`
		Pages     int    `json:"pages"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	// 优先用采集源 id（后台页面选源），兼容手填地址
	if in.SourceID > 0 {
		url, err := h.repo.CollectSourceURL(r.Context(), in.SourceID)
		if err != nil {
			transport.FailMsg(w, apierr.ParamInvalid, "采集源不存在")
			return
		}
		in.SourceURL = url
	}
	if in.SourceURL == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "采集源地址不能为空")
		return
	}
	if in.Pages <= 0 || in.Pages > 50 {
		in.Pages = 1
	}
	job := collect.Job{
		ID:         time.Now().Format("20060102150405"),
		SourceID:   in.SourceID,
		SourceURL:  in.SourceURL,
		Pages:      in.Pages,
		EnqueuedAt: time.Now(),
	}
	if err := h.queue.Enqueue(job); err != nil {
		failInternal(w, r, "入队失败", err)
		return
	}
	transport.OKMsg(w, "已入队", map[string]string{"id": job.ID})
}

// ListSources 返回采集源。
func (h *AdminCollect) ListSources(w http.ResponseWriter, r *http.Request) {
	list, err := h.repo.ListCollectSources(r.Context())
	if err != nil {
		failInternal(w, r, "采集源列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// SaveSource 新增或更新采集源。
func (h *AdminCollect) SaveSource(w http.ResponseWriter, r *http.Request) {
	var in mysql.CollectSourceRow
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.APIURL == "" || in.Name == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "名称与地址不能为空")
		return
	}
	if in.APIType == 0 {
		in.APIType = 1
	}
	if in.APIMid == 0 {
		in.APIMid = 1
	}
	if in.Status == "" {
		in.Status = "published"
	}
	id, err := h.repo.SaveCollectSource(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeleteSource 删除采集源。
func (h *AdminCollect) DeleteSource(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.repo.DeleteCollectSource(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ListJobs 返回采集任务历史。
func (h *AdminCollect) ListJobs(w http.ResponseWriter, r *http.Request) {
	list, err := h.repo.ListCollectJobs(r.Context(), atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "采集任务列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}
