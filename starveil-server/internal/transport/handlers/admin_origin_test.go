package handlers

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestSameOriginRejectsCrossSite 写请求只接受本站来源。
// 同源 XSS 仍能过这一层（它本来就在本站），但跨站表单/iframe 到不了后台写接口。
func TestSameOriginRejectsCrossSite(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://admin.example.com/admin/api/settings", nil)
	req.Host = "admin.example.com"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("Origin", "https://evil.example")

	if sameOrigin(req) {
		t.Fatal("跨站 Origin 应被拒绝")
	}
}

// TestSameOriginAcceptsSameSite 正常后台请求：Origin 与 Host 一致。
func TestSameOriginAcceptsSameSite(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://admin.example.com/admin/api/settings", nil)
	req.Host = "admin.example.com"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("Origin", "https://admin.example.com")

	if !sameOrigin(req) {
		t.Fatal("同源 Origin 应放行")
	}
}

// TestSameOriginIgnoresDefaultPort Origin 省略 443、Host 带端口时也要认。
func TestSameOriginIgnoresDefaultPort(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://admin.example.com/admin/api/settings", nil)
	req.Host = "admin.example.com:443"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("Origin", "https://admin.example.com")

	if !sameOrigin(req) {
		t.Fatal("默认端口差异不应导致误拒")
	}
}

// TestSameOriginRejectsSchemeMismatch http 页面打 https 后台同样是跨源。
func TestSameOriginRejectsSchemeMismatch(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "https://admin.example.com/admin/api/settings", nil)
	req.Host = "admin.example.com"
	req.Header.Set("X-Forwarded-Proto", "https")
	req.Header.Set("Origin", "http://admin.example.com")

	if sameOrigin(req) {
		t.Fatal("scheme 不一致应被拒绝")
	}
}

// TestSameOriginAllowsNonBrowserClients curl / smoke / 部署脚本没有 Origin，
// 不能因为加了这层校验把运维命令打死。
func TestSameOriginAllowsNonBrowserClients(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/admin/api/settings", nil)
	req.Host = "127.0.0.1:8080"

	if !sameOrigin(req) {
		t.Fatal("没有 Origin / Sec-Fetch-Site 的脚本请求应放行")
	}
}

// TestSameOriginUsesSecFetchSite 没有 Origin 时看浏览器写入的 Sec-Fetch-Site。
func TestSameOriginUsesSecFetchSite(t *testing.T) {
	cross := httptest.NewRequest(http.MethodPost, "https://admin.example.com/admin/api/settings", nil)
	cross.Host = "admin.example.com"
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if sameOrigin(cross) {
		t.Fatal("Sec-Fetch-Site: cross-site 应被拒绝")
	}

	same := httptest.NewRequest(http.MethodPost, "https://admin.example.com/admin/api/settings", nil)
	same.Host = "admin.example.com"
	same.Header.Set("Sec-Fetch-Site", "same-origin")
	if !sameOrigin(same) {
		t.Fatal("Sec-Fetch-Site: same-origin 应放行")
	}
}

// TestUnsafeMethod 只有写操作需要校验，GET 读接口不受影响。
func TestUnsafeMethod(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		if !unsafeMethod(method) {
			t.Fatalf("%s 应视为写操作", method)
		}
	}
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		if unsafeMethod(method) {
			t.Fatalf("%s 不应触发来源校验", method)
		}
	}
}
