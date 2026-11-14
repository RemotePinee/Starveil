package handlers

import (
	"errors"
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// Account 是账号域的 HTTP 处理器（登录 / 注册 / 资料 / 改名）。
type Account struct {
	svc *service.AccountService
}

// NewAccount 构造处理器。
func NewAccount(svc *service.AccountService) *Account { return &Account{svc: svc} }

// Register 挂载账号相关接口。
//
// 路径与客户端 ApiPaths 对齐：v1.auth/login、v1.auth/register、
// v1.user/detail、v1.user/index。
func (h *Account) Register(d *transport.Dispatcher) {
	d.Handle(http.MethodPost, "v1.auth", "login", h.login)
	d.Handle(http.MethodPost, "v1.auth", "register", h.register)
	d.Handle(http.MethodGet, "v1.user", "detail", h.detail)
	d.Handle(http.MethodPost, "v1.user", "index", h.updateIndex)
	h.RegisterActivity(d)
	h.RegisterCommerce(d)
	h.RegisterTask(d)
	h.RegisterPayInfo(d)
	h.RegisterAuthExtra(d)
}

func (h *Account) login(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	sess, err := h.svc.Login(r.Context(), r.PostFormValue("user_name"), r.PostFormValue("user_pwd"), clientIP(r))
	if err != nil {
		transport.FailMsg(w, accountErrCode(err), err.Error())
		return
	}
	setSessionCookies(w, r, sess)
	transport.OK(w, toAccountDTO(sess.Profile))
}

func (h *Account) register(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	sess, err := h.svc.Register(r.Context(), r.PostFormValue("user_name"), r.PostFormValue("user_pwd"), clientIP(r))
	if err != nil {
		transport.FailMsg(w, accountErrCode(err), err.Error())
		return
	}
	setSessionCookies(w, r, sess)
	transport.OK(w, toAccountDTO(sess.Profile))
}

func (h *Account) detail(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	profile, err := h.svc.Detail(r.Context(), id)
	if err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OK(w, toAccountDTO(profile))
}

func (h *Account) updateIndex(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if err := h.svc.UpdateNickname(r.Context(), id, r.PostFormValue("user_nick_name")); err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OKMsg(w, "已更新", nil)
}

// currentAccount 从 cookie 还原登录态；失败时已写响应。
func (h *Account) currentAccount(w http.ResponseWriter, r *http.Request) (int64, bool) {
	cUserID, err := r.Cookie(account.CookieUserID)
	if err != nil {
		transport.Fail(w, apierr.Unauthorized)
		return 0, false
	}
	cName, err := r.Cookie(account.CookieUserName)
	if err != nil {
		transport.Fail(w, apierr.Unauthorized)
		return 0, false
	}
	cCheck, err := r.Cookie(account.CookieUserCheck)
	if err != nil {
		transport.Fail(w, apierr.Unauthorized)
		return 0, false
	}
	id, err := h.svc.Authenticate(r.Context(), atoi64(cUserID.Value), cName.Value, cCheck.Value)
	if err != nil {
		transport.Fail(w, apierr.Unauthorized)
		return 0, false
	}
	return id, true
}

// currentAccountOrZero 尝试取登录态；未登录返回 (0,false) 但不写响应。
func (h *Account) currentAccountOrZero(r *http.Request) (int64, bool) {
	cID, err1 := r.Cookie(account.CookieUserID)
	cName, err2 := r.Cookie(account.CookieUserName)
	cCheck, err3 := r.Cookie(account.CookieUserCheck)
	if err1 != nil || err2 != nil || err3 != nil {
		return 0, false
	}
	id, err := h.svc.Authenticate(r.Context(), atoi64(cID.Value), cName.Value, cCheck.Value)
	if err != nil {
		return 0, false
	}
	return id, true
}

// accountErrCode 把业务错误映射成响应码。
func accountErrCode(err error) apierr.Code {
	switch {
	case errors.Is(err, service.ErrBadCredentials):
		return apierr.Unauthorized
	case errors.Is(err, service.ErrBanned):
		return apierr.Forbidden
	case errors.Is(err, service.ErrUsernameTaken),
		errors.Is(err, service.ErrWeakInput),
		errors.Is(err, service.ErrCardInvalid),
		errors.Is(err, service.ErrWithdrawTooSmall),
		errors.Is(err, service.ErrInsufficientPoints),
		errors.Is(err, service.ErrOrderNotFound):
		return apierr.ParamInvalid
	default:
		return apierr.Internal
	}
}
