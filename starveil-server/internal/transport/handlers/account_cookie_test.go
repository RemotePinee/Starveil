package handlers

import (
	"net/http/httptest"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/service"
)

// TestSessionCookiesAreHTTPOnly 锁住浏览器脚本不能读取会话校验串。
// 原生客户端走 OkHttp CookieJar，HttpOnly 不影响它读取 Set-Cookie。
func TestSessionCookiesAreHTTPOnly(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "https://example.com/api/v1.auth/login", nil)
	setSessionCookies(rec, req, service.Session{AccountID: 7, Username: "demo", UserCheck: "check"})

	cookies := rec.Result().Cookies()
	if len(cookies) != 3 {
		t.Fatalf("期望 3 个会话 cookie，实际 %d", len(cookies))
	}
	for _, c := range cookies {
		if !c.HttpOnly {
			t.Fatalf("%s 必须 HttpOnly", c.Name)
		}
		if !c.Secure {
			t.Fatalf("%s 在 https 请求下必须 Secure", c.Name)
		}
	}
}
