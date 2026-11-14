package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminManage 是后台片库/订单/提现/用户的处理器。
type AdminManage struct {
	svc *service.AdminManageService
}

// NewAdminManage 构造处理器。
func NewAdminManage(svc *service.AdminManageService) *AdminManage {
	return &AdminManage{svc: svc}
}

// ListVods 分页查片库。
func (h *AdminManage) ListVods(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, total, err := h.svc.Vods(r.Context(), mysql.AdminVodFilter{
		Keyword:    q.Get("wd"),
		CategoryID: atoi(q.Get("category_id")),
		Status:     q.Get("status"),
		Page:       atoi(q.Get("page")),
		Limit:      atoi(q.Get("limit")),
	})
	if err != nil {
		failInternal(w, r, "后台片库查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

// ListOrders 分页查订单。
func (h *AdminManage) ListOrders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, total, err := h.svc.Orders(r.Context(), q.Get("status"), atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "后台订单查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

// ListWithdraws 返回提现申请分页。
func (h *AdminManage) ListWithdraws(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, total, err := h.svc.Withdraws(r.Context(), q.Get("status"), atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "后台提现查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

// ReviewWithdraw 审核提现：{id, action, remark}。
func (h *AdminManage) ReviewWithdraw(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int64  `json:"id"`
		Action string `json:"action"`
		Remark string `json:"remark"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.ReviewWithdraw(r.Context(), in.ID, in.Action, in.Remark); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已处理", nil)
}

// ListUsers 分页查用户。
func (h *AdminManage) ListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, total, err := h.svc.Users(r.Context(), q.Get("wd"), atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		failInternal(w, r, "后台用户查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

// UpdateUser 改用户组与状态：{id, group_id, status}。
func (h *AdminManage) UpdateUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID      int64  `json:"id"`
		GroupID int    `json:"group_id"`
		Status  string `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.UpdateUser(r.Context(), in.ID, in.GroupID, in.Status); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已更新", nil)
}

// Overview 返回总览统计。
func (h *AdminManage) Overview(w http.ResponseWriter, r *http.Request) {
	row, err := h.svc.Overview(r.Context())
	if err != nil {
		failInternal(w, r, "后台总览失败", err)
		return
	}
	transport.OK(w, row)
}
