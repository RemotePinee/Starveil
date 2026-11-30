package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
)

// 客户端登录态的补充能力：给静态资源归属校验复用 cookie，以及清 cookie。
// 单独成文件是为了不和账号主流程的文件互相覆盖（那里正交由另一处改动维护）。

// AccountIDFrom 从 cookie 还原账号 id，供 /upload/withdraw/ 的归属校验使用。
//
// 与 currentAccountOrZero 同源：未登录返回 (0,false) 且**不写响应**——
// 静态资源校验失败时要交回 404，不能告诉探测者"这里确实有文件，只是你没登录"。
func (h *Account) AccountIDFrom(r *http.Request) (int64, bool) {
	return h.currentAccountOrZero(r)
}

// clearSessionCookies 清掉三个登录态 cookie。
//
// 属性与 setSessionCookies 一一对应（同 Path、同 Secure、同 HttpOnly、同 SameSite），
// 否则浏览器会留下一个同名但不同作用域的旧值，登出看起来"没生效"。
func clearSessionCookies(w http.ResponseWriter, r *http.Request) {
	secure := isHTTPS(r)
	names := []string{account.CookieUserCheck, account.CookieUserName, account.CookieUserID}
	for _, name := range names {
		http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure 由 isHTTPS(r) 按请求协议动态设置；HttpOnly 与 SameSite 已显式开启
			Name: name, Value: "", Path: "/", MaxAge: -1,
			Secure: secure, HttpOnly: true, SameSite: http.SameSiteLaxMode,
		})
	}
	expireAssistantCookie(w)
}
