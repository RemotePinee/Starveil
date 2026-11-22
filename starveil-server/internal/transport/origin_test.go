package transport

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDispatcherRejectsCrossSiteWrite(t *testing.T) {
	d := NewDispatcher()
	called := false
	d.Handle(http.MethodPost, "v1.test", "write", func(w http.ResponseWriter, _ *http.Request) {
		called = true
	})

	r := httptest.NewRequest(http.MethodPost, "https://starveil.example/api/v1.test/write", nil)
	r.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, r)
	if called {
		t.Fatal("跨站写请求不应进入 handler")
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("期望 403，实际 %d", rec.Code)
	}
}

func TestBrowserCrossSiteWrite(t *testing.T) {
	tests := []struct {
		name    string
		method  string
		origin  string
		site    string
		forward string
		want    bool
	}{
		{name: "GET 不受来源限制", method: http.MethodGet, origin: "https://evil.example"},
		{name: "同源写请求", method: http.MethodPost, origin: "https://starveil.example", forward: "https"},
		{name: "跨源写请求", method: http.MethodPost, origin: "https://evil.example", forward: "https", want: true},
		{name: "协议不符", method: http.MethodPost, origin: "http://starveil.example", forward: "https", want: true},
		{name: "没有 Origin 的脚本请求放行", method: http.MethodPost},
		{name: "Sec-Fetch-Site 同源", method: http.MethodPost, site: "same-origin", forward: "https"},
		{name: "Sec-Fetch-Site 跨站", method: http.MethodPost, site: "cross-site", forward: "https", want: true},
		{name: "空 Origin 也拒绝", method: http.MethodPost, origin: "null", want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(tc.method, "https://starveil.example/api/v1.user/index", nil)
			if tc.forward != "" {
				r.Header.Set("X-Forwarded-Proto", tc.forward)
			}
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.site != "" {
				r.Header.Set("Sec-Fetch-Site", tc.site)
			}
			if got := browserCrossSiteWrite(r); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}
