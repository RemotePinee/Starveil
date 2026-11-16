package handlers

import (
	"fmt"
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

// SetOrderStatus 改订单状态：{order_no, status}，status 只接受 paid / closed。
func (h *AdminManage) SetOrderStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		OrderNo string `json:"order_no"`
		Status  string `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	applied, err := h.svc.SetOrderStatus(r.Context(), in.OrderNo, in.Status)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	if !applied {
		transport.FailMsg(w, apierr.ParamInvalid, "订单已处理，未改动")
		return
	}
	transport.OKMsg(w, "已更新", nil)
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

// UserDetail 用户详情：GET /admin/api/users/detail?id=
func (h *AdminManage) UserDetail(w http.ResponseWriter, r *http.Request) {
	d, err := h.svc.UserDetail(r.Context(), int64(atoi(r.URL.Query().Get("id"))))
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, d)
}

// VodDetail 片库详情：GET /admin/api/vods/detail?id=
func (h *AdminManage) VodDetail(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.VodDetail(r.Context(), atoi(r.URL.Query().Get("id")))
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, v)
}

// UpdateVod 改影片分类/状态：POST {id, category_id, status}
func (h *AdminManage) UpdateVod(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID         int    `json:"id"`
		CategoryID int    `json:"category_id"`
		Status     string `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.UpdateVod(r.Context(), in.ID, in.CategoryID, in.Status); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已更新", nil)
}

// ExportOrders 导出订单 CSV。
func (h *AdminManage) ExportOrders(w http.ResponseWriter, r *http.Request) {
	list, _, err := h.svc.Orders(r.Context(), r.URL.Query().Get("status"), 1, 1000)
	if err != nil {
		failInternal(w, r, "导出订单失败", err)
		return
	}
	rows := make([][]string, 0, len(list))
	for _, o := range list {
		rows = append(rows, []string{o.OrderNo, o.Username, fmt.Sprintf("%.2f", o.Amount),
			o.Payment, o.Status, o.Plan, o.CreatedAt})
	}
	writeCSV(w, "orders", []string{"单号", "用户", "金额", "渠道", "状态", "套餐", "时间"}, rows)
}

// ExportWithdraws 导出提现 CSV。
func (h *AdminManage) ExportWithdraws(w http.ResponseWriter, r *http.Request) {
	list, _, err := h.svc.Withdraws(r.Context(), r.URL.Query().Get("status"), 1, 1000)
	if err != nil {
		failInternal(w, r, "导出提现失败", err)
		return
	}
	rows := make([][]string, 0, len(list))
	for _, d := range list {
		rows = append(rows, []string{fmt.Sprintf("%d", d.ID), d.Username, fmt.Sprintf("%.2f", d.Amount),
			d.Method, d.Realname, d.AccountInfo, d.Status, d.CreatedAt})
	}
	writeCSV(w, "withdraws", []string{"ID", "用户", "金额", "方式", "姓名", "账号", "状态", "时间"}, rows)
}

// Trend 入库趋势：GET /admin/api/overview/trend?days=14
func (h *AdminManage) Trend(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Trend(r.Context(), atoi(r.URL.Query().Get("days")))
	if err != nil {
		failInternal(w, r, "入库趋势查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// OrdersTrend 订单趋势：GET /admin/api/overview/orders-trend?days=7
func (h *AdminManage) OrdersTrend(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.OrdersTrend(r.Context(), atoi(r.URL.Query().Get("days")))
	if err != nil {
		failInternal(w, r, "订单趋势查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}
