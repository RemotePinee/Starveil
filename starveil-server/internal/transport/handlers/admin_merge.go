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

// MergePreflight 计算合并计划：POST collect/merge/preflight
//
// body: {"target_vod_id":1,"merge_vod_ids":[2,3]}
//
// 只读：不写库、不取锁、不写审计。返回 sid 分配、各引用表搬运行数、冲突清单与
// 指纹；apply 时带上指纹，服务端在事务内重算，不一致返回 state_changed。
func (h *AdminCollect) MergePreflight(w http.ResponseWriter, r *http.Request) {
	var in struct {
		TargetVodID int   `json:"target_vod_id"`
		MergeVodIDs []int `json:"merge_vod_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		transport.Fail(w, apierr.ParamInvalid)
		return
	}
	plan, err := h.svc.MergePreflight(r.Context(), in.TargetVodID, in.MergeVodIDs)
	if err != nil {
		switch {
		case errors.Is(err, mysql.ErrNotFound):
			transport.Fail(w, apierr.NotFound)
		case errors.Is(err, mysql.ErrMergeBlocked):
			transport.FailMsg(w, apierr.Conflict, "作品不可合并（已删/已合并/legacy_sparse）")
		case errors.Is(err, mysql.ErrWeakMergeInput):
			transport.Fail(w, apierr.ParamInvalid)
		case errors.Is(err, service.ErrWeakInput):
			transport.Fail(w, apierr.ParamInvalid)
		default:
			failInternal(w, r, "合并预检失败", err)
		}
		return
	}
	transport.OK(w, plan)
}
