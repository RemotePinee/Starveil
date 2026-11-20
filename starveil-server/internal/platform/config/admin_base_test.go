package config

import "testing"

// TestNormalizeAdminBase 只做格式归一：补前后斜杠，不把非法值改成"看起来能用"。
func TestNormalizeAdminBase(t *testing.T) {
	cases := map[string]string{
		"":          DefaultAdminBase,
		"/admin/":   "/admin/",
		"/ops":      "/ops/",
		"ops/":      "/ops/",
		" /ops-1/ ": "/ops-1/",
	}
	for raw, want := range cases {
		if got := normalizeAdminBase(raw); got != want {
			t.Fatalf("normalizeAdminBase(%q) = %q，期望 %q", raw, got, want)
		}
	}
}

// TestCheckAdminBase 根路径、空段、大写与非法字符都拒绝。
func TestCheckAdminBase(t *testing.T) {
	valid := []string{"/admin/", "/ops-1/", "/backstage/"}
	for _, base := range valid {
		if msg := (Config{AdminBase: base}).checkAdminBase(); msg != "" {
			t.Fatalf("%q 应通过校验，实际 %q", base, msg)
		}
	}
	invalid := []string{"/", "admin", "/Admin/", "/ops//x/", "/ops/../x/", "/ops x/"}
	for _, base := range invalid {
		if msg := (Config{AdminBase: base}).checkAdminBase(); msg == "" {
			t.Fatalf("%q 应被拒绝", base)
		}
	}
}
