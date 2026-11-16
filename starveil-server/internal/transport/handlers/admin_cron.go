package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/schedule"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminCron 是定时任务的后台处理器。
type AdminCron struct {
	svc    *service.AdminCronService
	runner *schedule.Runner
}

// NewAdminCron 构造处理器；runner 为 nil 时"立即执行"不可用。
func NewAdminCron(svc *service.AdminCronService, runner *schedule.Runner) *AdminCron {
	return &AdminCron{svc: svc, runner: runner}
}

// List 返回定时任务。
func (h *AdminCron) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Tasks(r.Context())
	if err != nil {
		failInternal(w, r, "定时任务列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// Save 新增或更新：{id,name,action,cron_expr,params,enabled}。
//
// 必填项与表达式解析在服务层校验：表达式写错的任务永远不触发，
// 必须在保存时就报回来。
func (h *AdminCron) Save(w http.ResponseWriter, r *http.Request) {
	var in mysql.CronRow
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.Save(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// Delete 删除定时任务。
func (h *AdminCron) Delete(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.Delete(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// RunNow 立即执行一次：{id}。
func (h *AdminCron) RunNow(w http.ResponseWriter, r *http.Request) {
	if h.runner == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "调度器未启动")
		return
	}
	var in struct {
		ID int `json:"id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	result, err := h.runner.ExecNow(r.Context(), in.ID)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, result)
		return
	}
	transport.OKMsg(w, result, nil)
}
