package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// 设备登录、短信验证码、找回密码与登出（对齐客户端 v1.auth/*）。

// RegisterAuthExtra 挂载设备登录、短信与登出接口。
func (h *Account) RegisterAuthExtra(d *transport.Dispatcher) {
	d.Handle(http.MethodPost, "v1.auth", "deviceLogin", h.deviceLogin)
	d.Handle(http.MethodGet, "v1.auth", "registerSms", h.registerSms)
	d.Handle(http.MethodGet, "v1.auth", "findpasssms", h.findpassSms)
	d.Handle(http.MethodGet, "v1.auth", "findpass", h.findpass)
	d.Handle(http.MethodPost, "v1.auth", "findpass", h.findpass)
	// Web 端已经接入这个路径；App 的 ApiPaths 里还没有 logout（旧插件是 main/postLogout），
	// 后续发版再接。登出必须由服务端轮换会话盐，客户端自己删 cookie 不算吊销——
	// 被复制走的 cookie 照样能用；Cookie 已设 HttpOnly，Web 也无法只靠 JS 清理。
	d.Handle(http.MethodPost, "v1.auth", "logout", h.logout)
}

func (h *Account) deviceLogin(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	token := r.PostFormValue("device_token")
	if token == "" {
		token = r.PostFormValue("token")
	}
	// IP 维度频控与"同 IP 每小时建号上限"都在 DeviceLoginFrom 里，
	// 走 DeviceLogin（丢 IP）等于把这两道防线关掉。
	sess, err := h.svc.DeviceLoginFrom(r.Context(), token, clientIP(r))
	if err != nil {
		// 频控要回 429 而不是参数错误：客户端据此退避，而不是提示用户"设备标识不合法"。
		transport.Fail(w, smsErrCode(err))
		return
	}
	setSessionCookies(w, r, sess)
	// 客户端读 data.token 落盘（服务端恢复场景会换发新 token）；
	// 这里回本次请求带的 token，空值表示沿用本地那份。
	transport.OK(w, dto.DeviceLoginResp{Token: token})
}

func (h *Account) registerSms(w http.ResponseWriter, r *http.Request) {
	h.sendSms(w, r, "register")
}

func (h *Account) findpassSms(w http.ResponseWriter, r *http.Request) {
	h.sendSms(w, r, "findpass")
}

// sendSms 统一处理两类验证码发送。
func (h *Account) sendSms(w http.ResponseWriter, r *http.Request, purpose string) {
	_ = r.ParseForm()
	if err := h.svc.SendSms(r.Context(), phoneOf(r), purpose, clientIP(r)); err != nil {
		failMapped(w, r, smsErrCode(err), "发送验证码失败", err)
		return
	}
	transport.OKMsg(w, "已发送", nil)
}

// findpass 找回密码：客户端是 **GET + query**（to / user_pwd / user_pwd2 / code），
// 旧调用是 POST 表单的 phone / new_password。两套键名都认。
func (h *Account) findpass(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	pwd, msg := newPasswordOf(r)
	if msg != "" {
		transport.FailMsg(w, apierr.ParamInvalid, msg)
		return
	}
	sess, err := h.svc.FindPass(r.Context(), phoneOf(r), r.FormValue("code"), pwd, clientIP(r))
	if err != nil {
		failMapped(w, r, smsErrCode(err), "重置密码失败", err)
		return
	}
	setSessionCookies(w, r, sess)
	// 客户端声明 ApiEnvelopeDto<String>：data 必须是字符串或 null，出对象会解析失败
	transport.OKMsg(w, "密码已重置", "")
}

// phoneOf 取手机号：客户端传 `to`，老调用传 `phone` 或 `mobile`。
//
// 顺序固定为 本次新键 → 旧键：两套同时传时以客户端那份为准，不让旧参数覆盖新参数。
func phoneOf(r *http.Request) string {
	for _, key := range []string{"to", "phone", "mobile"} {
		if v := strings.TrimSpace(r.FormValue(key)); v != "" {
			return v
		}
	}
	return ""
}

// newPasswordOf 取新密码：客户端传 user_pwd（确认密码 user_pwd2），旧调用传 new_password。
//
// 第二个返回值是给用户看的错误文案，空串表示通过。两次密码都传时必须一致，
// 只传一次是合法的（GET 链路的旧调用方不传确认框）。
func newPasswordOf(r *http.Request) (string, string) {
	pwd := strings.TrimSpace(r.FormValue("user_pwd"))
	if pwd == "" {
		pwd = strings.TrimSpace(r.FormValue("new_password"))
	}
	if pwd == "" {
		return "", "请输入新密码"
	}
	if confirm := strings.TrimSpace(r.FormValue("user_pwd2")); confirm != "" && confirm != pwd {
		return "", "两次输入的密码不一致"
	}
	return pwd, ""
}

// logout 吊销登录态：轮换会话盐 + 清 cookie。
//
// 未登录或 cookie 已失效时直接清 cookie 返回成功——登出必须是幂等的，
// 否则客户端在"已掉线"状态下会被一个 401 卡住退不出去。
func (h *Account) logout(w http.ResponseWriter, r *http.Request) {
	if id, ok := h.currentAccountOrZero(r); ok {
		if err := h.svc.Logout(r.Context(), id); err != nil {
			failInternal(w, r, "登出失败", err)
			return
		}
	}
	clearSessionCookies(w, r)
	transport.OKMsg(w, "已退出", nil)
}

// smsErrCode 把短信相关错误映射成响应码。
//
// 超频与拉黑都回 429：客户端据此提示"稍后再试"，而不是"参数错误"——
// 后者会让用户反复重试，正好把退避期越拖越长。
func smsErrCode(err error) apierr.Code {
	switch {
	case err == nil:
		return apierr.OK
	case errors.Is(err, service.ErrTooManyAttempts),
		errors.Is(err, service.ErrSmsTooOften),
		errors.Is(err, service.ErrSmsBlocked),
		// 同一 IP 每小时建号超限：这也是"稍后再试"，不是参数错。
		errors.Is(err, service.ErrDeviceLoginLimited):
		return apierr.TooManyRequests
	default:
		return apierr.ParamInvalid
	}
}
