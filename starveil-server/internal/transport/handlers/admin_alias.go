package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// ListAliases 是后台同源别名列表：GET collect/aliases?primary_vod_id=&source_id=&page=&limit=
//
// 只读 duplicate 绑定；这些行没有剧集，误判时内容会被隐起来，所以旁边必须有撤销入口。
func (h *AdminCollect) ListAliases(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	out, err := h.svc.ListAliases(r.Context(),
		atoi(q.Get("primary_vod_id")), atoi(q.Get("source_id")),
		atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "别名列表查询失败", err)
		return
	}
	transport.OK(w, out)
}

// UndoAlias 撤销一条同源别名：POST collect/aliases/undo
//
// body: {"source_site_id":1,"source_vod_id":"123","mode":"promote"|"new_vod"}
//
// promote  = 把绑定改回 active，仍挂当前作品（其实同一部片）；
// new_vod  = 复制当前作品为 draft 新作品，把绑定迁过去（其实两部不同作品）。
// 都不会立刻补剧集：等该源下一轮采集补齐，返回体里的 vod_id 是最终归属。
func (h *AdminCollect) UndoAlias(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SourceSiteID int    `json:"source_site_id"`
		SourceVodID  string `json:"source_vod_id"`
		Mode         string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	id, err := h.svc.UndoAlias(r.Context(), in.SourceSiteID, in.SourceVodID, in.Mode)
	if err != nil {
		switch {
		case errors.Is(err, mysql.ErrNotFound):
			transport.Fail(w, apierr.NotFound)
		case errors.Is(err, mysql.ErrNotAlias):
			transport.FailMsg(w, apierr.Conflict, "该绑定不是同源别名")
		case errors.Is(err, service.ErrWeakInput):
			transport.Fail(w, apierr.ParamInvalid)
		default:
			failInternal(w, r, "撤销别名失败", err)
		}
		return
	}
	transport.OK(w, map[string]int{"vod_id": id})
}
