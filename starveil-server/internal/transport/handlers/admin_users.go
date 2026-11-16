package handlers

import (
	"errors"
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/admin"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminUsers 管理后台管理员账号（谁可以登录后台）。
type AdminUsers struct {
	svc *service.AdminUsersService
}

// NewAdminUsers 构造处理器。
func NewAdminUsers(svc *service.AdminUsersService) *AdminUsers { return &AdminUsers{svc: svc} }

// List 返回管理员列表。
func (h *AdminUsers) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Admins(r.Context())
	if err != nil {
		failInternal(w, r, "管理员列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// Create 新建管理员：{username, password}。
//
// 账号长度、口令强度与哈希都在服务层；口令哈希失败属于服务端故障，
// 由 failAdminUser 按 500 处理，不伪装成"账号已存在"。
func (h *AdminUsers) Create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.Create(r.Context(), in.Username, in.Password)
	if err != nil {
		failAdminUser(w, r, err)
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// ResetPassword 重置口令：{id, password}；会吊销该账号现有会话。
func (h *AdminUsers) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID       int    `json:"id"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.ResetPassword(r.Context(), in.ID, in.Password); err != nil {
		failAdminUser(w, r, err)
		return
	}
	transport.OKMsg(w, "口令已重置，该账号需要重新登录", nil)
}

// SetStatus 启用/停用：{id, status}；停用会立即吊销会话。
func (h *AdminUsers) SetStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int    `json:"id"`
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	// 停用前确认不会把系统里最后一个可用管理员关掉，也不能停用当前登录的账号
	if err := h.svc.SetStatus(r.Context(), sessionTokenHash(r), in.ID, in.Status); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已更新", nil)
}

// Delete 删除管理员：DELETE /admin/api/adminusers/{id}
func (h *AdminUsers) Delete(w http.ResponseWriter, r *http.Request, id int) {
	// 复用同一套约束：不能删当前登录账号，也不能删到没人能进后台
	if err := h.svc.Delete(r.Context(), sessionTokenHash(r), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除，该账号会话已失效", nil)
}

// sessionTokenHash 是当前请求的会话令牌哈希，用来判定"是否在操作自己"。
func sessionTokenHash(r *http.Request) string {
	return admin.HashToken(sessionToken(r))
}

// failAdminUser 把服务层错误翻成响应。
//
// 服务层用 AdminUserError 区分"入参问题（400，文案可直接展示）"与
// "服务端故障（500，如口令哈希失败）"；后者伪装成 400 会让运营一直重试。
func failAdminUser(w http.ResponseWriter, r *http.Request, err error) {
	var userErr *service.AdminUserError
	if !errors.As(err, &userErr) {
		failInternal(w, r, "后台管理员操作失败", err)
		return
	}
	if userErr.Internal {
		failInternal(w, r, userErr.Msg, userErr)
		return
	}
	transport.FailMsg(w, apierr.ParamInvalid, userErr.Msg)
}
