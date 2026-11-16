package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminCollect 是采集队列与采集源的后台接口。
type AdminCollect struct {
	queue *collect.Queue
	svc   *service.AdminCollectService
	// fetcher 只在"拉分类"和"测试连通性"两处用。
	// 单独持有一个 Fetcher（而不是每次 new）是为了复用同一个 http.Client，
	// 连接池与 SSRF 防护配置都在它身上。
	fetcher *collect.Fetcher
}

// NewAdminCollect 构造处理器；queue 为 nil 表示未配置 Redis。
func NewAdminCollect(q *collect.Queue, svc *service.AdminCollectService, f *collect.Fetcher) *AdminCollect {
	return &AdminCollect{queue: q, svc: svc, fetcher: f}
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

// enqueueRequest 是入队参数。
type enqueueRequest struct {
	SourceID  int    `json:"source_id"`
	SourceURL string `json:"source_url"`
	Pages     int    `json:"pages"`
}

// Enqueue 入队一次采集：{source_id | source_url, pages}。
func (h *AdminCollect) Enqueue(w http.ResponseWriter, r *http.Request) {
	if h.queue == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "未配置 REDIS_ADDR")
		return
	}
	in, ok := h.enqueueInput(w, r)
	if !ok {
		return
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

// enqueueInput 解析并校验入参。
//
// 地址校验放进入队之前：运营填错或被改时立刻报错，不用等 worker
// 把任务跑成失败再回来排查；真正的 SSRF 拦截在拨号阶段（见 collect.safedial）。
func (h *AdminCollect) enqueueInput(w http.ResponseWriter, r *http.Request) (enqueueRequest, bool) {
	var in enqueueRequest
	if !decodeJSON(w, r, &in) {
		return in, false
	}
	// 优先用采集源 id（后台页面选源），兼容手填地址
	if in.SourceID > 0 {
		target, err := h.svc.SourceURL(r.Context(), in.SourceID)
		if err != nil {
			transport.FailMsg(w, apierr.ParamInvalid, "采集源不存在")
			return in, false
		}
		in.SourceURL = target
	}
	if in.SourceURL == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "采集源地址不能为空")
		return in, false
	}
	if err := collect.ValidateSourceURL(in.SourceURL); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return in, false
	}
	if in.Pages <= 0 || in.Pages > 50 {
		in.Pages = 1
	}
	return in, true
}

// ListSources 返回采集源。
func (h *AdminCollect) ListSources(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Sources(r.Context())
	if err != nil {
		failInternal(w, r, "采集源列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// SaveSource 新增或更新采集源。
//
// 必填项与地址白名单在服务层校验（采集源地址是 SSRF 的入口）。
func (h *AdminCollect) SaveSource(w http.ResponseWriter, r *http.Request) {
	var in mysql.CollectSourceRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveSource(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeleteSource 删除采集源。
func (h *AdminCollect) DeleteSource(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteSource(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ListJobs 返回采集任务历史。
func (h *AdminCollect) ListJobs(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Jobs(r.Context(), atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "采集任务列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}
