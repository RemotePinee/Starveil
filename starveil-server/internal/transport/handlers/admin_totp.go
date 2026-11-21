package handlers

import (
	"errors"
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/admin"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// totpStatus 当前后台账号的两步验证状态；未启用时返回临时 secret 与 otpauth URL。
func (a *AdminRouter) totpStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := a.sessionAdminID(w, r)
	if !ok {
		return
	}
	setup, err := a.auth.SetupTOTP(r.Context(), id)
	if err != nil {
		failInternal(w, r, "读取两步验证状态失败", err)
		return
	}
	transport.OK(w, setup)
}

// enableTOTP 用 {secret, code} 启用两步验证；code 必须是当前 6 位动态码。
func (a *AdminRouter) enableTOTP(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Secret string `json:"secret"`
		Code   string `json:"code"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	id, ok := a.sessionAdminID(w, r)
	if !ok {
		return
	}
	if err := a.auth.EnableTOTP(r.Context(), id, in.Secret, in.Code); err != nil {
		if errors.Is(err, admin.ErrTOTPInvalid) {
			transport.FailMsg(w, apierr.ParamInvalid, "动态验证码错误，请确认手机时间后重试")
			return
		}
		transport.FailMsg(w, apierr.ParamInvalid, "两步验证配置不合法")
		return
	}
	transport.OKMsg(w, "两步验证已启用", map[string]bool{"enabled": true})
}

// disableTOTP 用当前口令关闭两步验证；防止会话被劫持后直接关掉。
func (a *AdminRouter) disableTOTP(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	id, ok := a.sessionAdminID(w, r)
	if !ok {
		return
	}
	if err := a.auth.DisableTOTP(r.Context(), id, in.Password); err != nil {
		if errors.Is(err, admin.ErrUnauthorized) {
			transport.FailMsg(w, apierr.Unauthorized, "口令错误")
			return
		}
		failInternal(w, r, "关闭两步验证失败", err)
		return
	}
	transport.OKMsg(w, "两步验证已关闭", map[string]bool{"enabled": false})
}

// sessionAdminID 取当前会话的管理员 id；失败时已写响应。
func (a *AdminRouter) sessionAdminID(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := a.auth.SessionAdminID(r.Context(), sessionToken(r))
	if err != nil || id == 0 {
		transport.Fail(w, apierr.Unauthorized)
		return 0, false
	}
	return id, true
}
