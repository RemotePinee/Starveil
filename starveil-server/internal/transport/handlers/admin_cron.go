package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/cron"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/schedule"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminCron 是定时任务的后台处理器。
type AdminCron struct {
	repo   *mysql.AdminOpsRepo
	runner *schedule.Runner
}

// NewAdminCron 构造处理器；runner 为 nil 时"立即执行"不可用。
func NewAdminCron(repo *mysql.AdminOpsRepo, runner *schedule.Runner) *AdminCron {
	return &AdminCron{repo: repo, runner: runner}
}

// List 返回定时任务。
func (h *AdminCron) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.repo.ListCron(r.Context())
	if err != nil {
		failInternal(w, r, "定时任务列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// Save 新增或更新：{id,name,action,cron_expr,params,enabled}。
func (h *AdminCron) Save(w http.ResponseWriter, r *http.Request) {
	var in mysql.CronRow
	if !decodeJSON(w, r, &in) {
		return
	}
	if in.Name == "" || in.Action == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "名称与动作不能为空")
		return
	}
	// 表达式必须在保存时就校验，避免写进去一个永远不触发的任务
	if _, err := cron.Parse(in.Expr); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	id, err := h.repo.SaveCron(r.Context(), in)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// Delete 删除定时任务。
func (h *AdminCron) Delete(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.repo.DeleteCron(r.Context(), id); err != nil {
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
