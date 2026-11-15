package handlers

import (
	"net/http"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/admin"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminUsers 管理后台管理员账号（谁可以登录后台）。
type AdminUsers struct {
	store *mysql.AdminAuthStore
}

// NewAdminUsers 构造处理器。
func NewAdminUsers(store *mysql.AdminAuthStore) *AdminUsers { return &AdminUsers{store: store} }

// List 返回管理员列表。
func (h *AdminUsers) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.store.ListAdminUsers(r.Context())
	if err != nil {
		failInternal(w, r, "管理员列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// Create 新建管理员：{username, password}。
func (h *AdminUsers) Create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Username)
	if len(name) < 3 || len(name) > 32 {
		transport.FailMsg(w, apierr.ParamInvalid, "账号长度需在 3-32 位")
		return
	}
	if len(in.Password) < 8 {
		transport.FailMsg(w, apierr.ParamInvalid, "口令至少 8 位")
		return
	}
	hash, err := account.HashPassword(in.Password)
	if err != nil {
		failInternal(w, r, "生成口令哈希失败", err)
		return
	}
	id, err := h.store.CreateAdminUser(r.Context(), name, hash)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "账号已存在或写入失败")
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
	if in.ID <= 0 || len(in.Password) < 8 {
		transport.FailMsg(w, apierr.ParamInvalid, "口令至少 8 位")
		return
	}
	hash, err := account.HashPassword(in.Password)
	if err != nil {
		failInternal(w, r, "生成口令哈希失败", err)
		return
	}
	if err := h.store.SetAdminPassword(r.Context(), in.ID, hash); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "账号不存在或重置失败")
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
	if in.Status != "active" && in.Status != "disabled" {
		transport.FailMsg(w, apierr.ParamInvalid, "状态只能是 active 或 disabled")
		return
	}
	// 停用前确认不会把系统里最后一个可用管理员关掉，也不能停用当前登录的账号
	if in.Status != "active" {
		if msg := h.canDisable(r, in.ID); msg != "" {
			transport.FailMsg(w, apierr.ParamInvalid, msg)
			return
		}
	}
	if err := h.store.SetAdminStatus(r.Context(), in.ID, in.Status); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "更新状态失败")
		return
	}
	transport.OKMsg(w, "已更新", nil)
}

// Delete 删除管理员：DELETE /admin/api/adminusers/{id}
func (h *AdminUsers) Delete(w http.ResponseWriter, r *http.Request, id int) {
	if id <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "非法账号 id")
		return
	}
	if msg := h.canDisable(r, id); msg != "" {
		// 复用同一套约束：不能删当前登录账号，也不能删到没人能进后台
		transport.FailMsg(w, apierr.ParamInvalid, msg)
		return
	}
	if err := h.store.DeleteAdminUser(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "账号不存在或删除失败")
		return
	}
	transport.OKMsg(w, "已删除，该账号会话已失效", nil)
}

// canDisable 返回拒绝原因；空字符串表示可以停用或删除。
//
// 两条约束：不能动当前登录的账号（否则自己把自己踢下线），
// 也不能把最后一个启用中的管理员停掉（否则没人能再进后台）。
func (h *AdminUsers) canDisable(r *http.Request, targetID int) string {
	self, err := h.store.SessionAdminID(r.Context(), admin.HashToken(sessionToken(r)))
	if err == nil && self == targetID {
		return "不能删除或停用当前登录的账号"
	}
	n, err := h.store.CountAdminUsers(r.Context())
	if err != nil {
		return "统计管理员失败"
	}
	if n <= 1 {
		return "至少保留一个启用状态的管理员"
	}
	return ""
}
