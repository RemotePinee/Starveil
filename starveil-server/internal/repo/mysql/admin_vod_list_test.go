package mysql

import "testing"

func TestAdminVodOrder(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"created", "v.created_at DESC, v.id DESC"},
		{"updated", "v.updated_at DESC, v.id DESC"},
		{"", "v.updated_at DESC, v.id DESC"},
		// 非白名单排序串必须退回默认，绝不透传进 SQL
		{"id; DROP TABLE vod", "v.updated_at DESC, v.id DESC"},
	}
	for _, c := range cases {
		if got := adminVodOrder(c.in); got != c.want {
			t.Fatalf("sort=%q 期望 %q 实际 %q", c.in, c.want, got)
		}
	}
}
