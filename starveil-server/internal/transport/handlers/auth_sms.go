package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// 设备登录与短信验证码（对齐客户端 v1.auth/*）。

// RegisterAuthExtra 挂载设备登录与短信接口。
func (h *Account) RegisterAuthExtra(d *transport.Dispatcher) {
	d.Handle(http.MethodPost, "v1.auth", "deviceLogin", h.deviceLogin)
	d.Handle(http.MethodGet, "v1.auth", "registerSms", h.registerSms)
	d.Handle(http.MethodGet, "v1.auth", "findpasssms", h.findpassSms)
	d.Handle(http.MethodGet, "v1.auth", "findpass", h.findpass)
	d.Handle(http.MethodPost, "v1.auth", "findpass", h.findpass)
}

func (h *Account) deviceLogin(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	token := r.PostFormValue("device_token")
	if token == "" {
		token = r.PostFormValue("token")
	}
	sess, err := h.svc.DeviceLogin(r.Context(), token)
	if err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	setSessionCookies(w, r, sess)
	transport.OK(w, toAccountDTO(sess.Profile))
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
	phone := r.FormValue("phone")
	if phone == "" {
		phone = r.FormValue("mobile")
	}
	if err := h.svc.SendSms(r.Context(), phone, purpose, clientIP(r)); err != nil {
		transport.FailMsg(w, smsErrCode(err), err.Error())
		return
	}
	transport.OKMsg(w, "已发送", nil)
}

func (h *Account) findpass(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	sess, err := h.svc.FindPass(r.Context(), r.FormValue("phone"),
		r.FormValue("code"), r.PostFormValue("new_password"))
	if err != nil {
		transport.FailMsg(w, smsErrCode(err), err.Error())
		return
	}
	setSessionCookies(w, r, sess)
	transport.OK(w, toAccountDTO(sess.Profile))
}

// smsErrCode 短信相关错误统一按参数错误回（含未配置通道、超频、码错误）。
func smsErrCode(err error) apierr.Code {
	if err == nil {
		return apierr.OK
	}
	return apierr.ParamInvalid
}
