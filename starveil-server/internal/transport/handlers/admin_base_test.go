package handlers

import "testing"

// TestAdminRouterBasePrefixes 页面、接口、cookie 三处必须同源。
// 任何一处仍写死 /admin 都会让自定义前缀在运行时半残。
func TestAdminRouterBasePrefixes(t *testing.T) {
	r := &AdminRouter{base: "/ops-1/"}
	if got := r.apiPrefix(); got != "/ops-1/api/" {
		t.Fatalf("apiPrefix = %q", got)
	}
	if got := r.cookiePath(); got != "/ops-1/" {
		t.Fatalf("cookiePath = %q", got)
	}

	def := &AdminRouter{}
	if got := def.apiPrefix(); got != "/admin/api/" {
		t.Fatalf("默认 apiPrefix = %q", got)
	}
	if got := def.cookiePath(); got != "/admin/" {
		t.Fatalf("默认 cookiePath = %q", got)
	}
}
