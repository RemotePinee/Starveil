package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminTask 是后台积分与任务管理处理器。
type AdminTask struct {
	svc *service.AdminTaskService
}

// NewAdminTask 构造处理器。
func NewAdminTask(svc *service.AdminTaskService) *AdminTask {
	return &AdminTask{svc: svc}
}

// List 返回全部任务及当日统计。
func (h *AdminTask) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListTasks(r.Context())
	if err != nil {
		failInternal(w, r, "积分任务列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// Save 新增或更新积分任务。
func (h *AdminTask) Save(w http.ResponseWriter, r *http.Request) {
	var in mysql.TaskAdminRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveTask(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// SetStatus 切换任务启停状态。
func (h *AdminTask) SetStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int `json:"id"`
		Status int `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	applied, err := h.svc.SetStatus(r.Context(), in.ID, in.Status)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"applied": applied})
}

// Delete 删除任务。
func (h *AdminTask) Delete(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteTask(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}
