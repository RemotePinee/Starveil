package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminVod 是后台选片的 HTTP 处理器。
type AdminVod struct {
	svc *service.AdminVodService
}

// NewAdminVod 构造处理器。
func NewAdminVod(svc *service.AdminVodService) *AdminVod { return &AdminVod{svc: svc} }

// Search 取片：GET /admin/api/vods?wd=谷&category_id=3&ids=1,2,3&limit=20
func (h *AdminVod) Search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	items, err := h.svc.Search(
		r.Context(), q.Get("wd"), atoi(q.Get("category_id")), parseIDList(q.Get("ids")), atoi(q.Get("limit")),
	)
	if err != nil {
		failInternal(w, r, "后台选片失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": toItemsDTO(items)})
}

// parseIDList 解析 "1,2,3"，非法片段直接丢弃（不因一个坏 id 让整个请求失败）。
func parseIDList(raw string) []int {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		id, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || id <= 0 {
			continue
		}
		out = append(out, id)
	}
	return out
}
