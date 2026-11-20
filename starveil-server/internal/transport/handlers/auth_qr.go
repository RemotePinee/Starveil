package handlers

import (
	"errors"
	"net/http"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// Web 扫码登录：v1.auth/qrCreate（Web 生成）→ App v1.auth/qrConfirm（确认）→
// Web v1.auth/qrPoll（拿会话）。二维码内容是 starveil://qrlogin?ticket=...，
// App 扫码后直接把 ticket 提交给 qrConfirm。
//
// 为什么不复用 v1.auth/login：扫码不传口令，签发的是同一套 cookie；
// 把"凭 ticket 换会话"塞进 login 会让口令校验那条路径多一个旁路。
func (h *Account) RegisterQR(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.auth", "qrCreate", h.qrCreate)
	d.Handle(http.MethodGet, "v1.auth", "qrPoll", h.qrPoll)
	d.Handle(http.MethodPost, "v1.auth", "qrConfirm", h.qrConfirm)
}

func (h *Account) qrCreate(w http.ResponseWriter, r *http.Request) {
	ticket, secret, ttl, err := h.qr.Create(clientIP(r))
	if errors.Is(err, service.ErrQRTooMany) {
		transport.Fail(w, apierr.TooManyRequests)
		return
	}
	if err != nil {
		failMapped(w, r, apierr.Internal, "二维码生成失败", err)
		return
	}
	transport.OK(w, map[string]any{
		"ticket":     ticket,
		"secret":     secret,
		"qr_text":    "starveil://qrlogin?ticket=" + ticket,
		"expires_in": int(ttl / time.Second),
	})
}

// qrPoll 由 Web 轮询：pending 一直等；confirmed 时把会话 cookie 写给这个浏览器。
//
// 过期/无效都返回 200 + status，前端据此画"二维码过期"，不把它当接口错误。
func (h *Account) qrPoll(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	status, sess, err := h.qr.Poll(r.Context(), q.Get("ticket"), q.Get("secret"))
	if errors.Is(err, service.ErrQRExpired) {
		transport.OK(w, map[string]any{"status": "expired"})
		return
	}
	if errors.Is(err, service.ErrQRInvalid) {
		transport.FailMsg(w, apierr.ParamInvalid, "二维码无效")
		return
	}
	if err != nil {
		failMapped(w, r, accountErrCode(err), "扫码登录失败", err)
		return
	}
	if status != service.QRConfirmed {
		transport.OK(w, map[string]any{"status": "pending"})
		return
	}
	setSessionCookies(w, r, sess)
	transport.OK(w, map[string]any{
		"status": "confirmed",
		"user":   toUserInfoDTO(sess.Profile, ""),
	})
}

// qrConfirm 由 App 调用：App 必须已登录（currentAccount），把 ticket 绑到当前账号。
func (h *Account) qrConfirm(w http.ResponseWriter, r *http.Request) {
	accountID, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	ticket := r.PostFormValue("ticket")
	switch err := h.qr.Confirm(ticket, accountID); {
	case errors.Is(err, service.ErrQRExpired):
		transport.FailMsg(w, apierr.ParamInvalid, "二维码已过期，请在网页刷新后重试")
	case errors.Is(err, service.ErrQRUsed):
		transport.FailMsg(w, apierr.ParamInvalid, "这个二维码已经被使用")
	case errors.Is(err, service.ErrQRInvalid):
		transport.FailMsg(w, apierr.ParamInvalid, "二维码无效")
	case err != nil:
		failMapped(w, r, apierr.Internal, "扫码确认失败", err)
	default:
		transport.OK(w, map[string]any{"status": "confirmed"})
	}
}
