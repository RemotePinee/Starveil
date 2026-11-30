package handlers

import (
	"net/http/httptest"
	"testing"
)

func TestEventOriginAllowed(t *testing.T) {
	t.Setenv("ASSISTANT_EVENT_ORIGINS", "")
	cases := []struct {
		name   string
		origin string
		host   string
		want   bool
	}{
		{"无 Origin（原生 App）", "", "vs.mnuk.cn", true},
		{"null Origin", "null", "vs.mnuk.cn", true},
		{"同源", "https://vs.mnuk.cn", "vs.mnuk.cn", true},
		{"跨源", "https://evil.example", "vs.mnuk.cn", false},
		{"非法 Origin", "://bad", "vs.mnuk.cn", false},
	}
	for _, c := range cases {
		r := httptest.NewRequest("POST", "http://"+c.host+"/api/v1.client/event", nil)
		if c.origin != "" {
			r.Header.Set("Origin", c.origin)
		}
		if got := eventOriginAllowed(r); got != c.want {
			t.Fatalf("%s: 期望 %v，实际 %v", c.name, c.want, got)
		}
	}
}

func TestEventOriginWhitelistOverridesHost(t *testing.T) {
	t.Setenv("ASSISTANT_EVENT_ORIGINS", "https://vs.mnuk.cn, https://other.example")
	r := httptest.NewRequest("POST", "http://api.example/api/v1.client/event", nil)
	r.Header.Set("Origin", "https://other.example")
	if !eventOriginAllowed(r) {
		t.Fatal("白名单内的 Origin 应放行")
	}
	r.Header.Set("Origin", "https://evil.example")
	if eventOriginAllowed(r) {
		t.Fatal("白名单外的 Origin 应拒绝")
	}
}
