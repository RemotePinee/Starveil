package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/RemotePinee/starveil-server/internal/collect"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminCollect 是采集队列的后台接口。
type AdminCollect struct {
	queue *collect.Queue
}

// NewAdminCollect 构造处理器；queue 为 nil 表示未配置 Redis。
func NewAdminCollect(q *collect.Queue) *AdminCollect { return &AdminCollect{queue: q} }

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
		SourceURL string `json:"source_url"`
		Pages     int    `json:"pages"`
	}
	if !decodeJSON(w, r, &in) {
		return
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
