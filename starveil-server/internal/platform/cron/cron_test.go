package cron

import (
	"testing"
	"time"
)

func at(hour, minute int) time.Time {
	return time.Date(2026, 11, 15, hour, minute, 0, 0, time.Local)
}

func TestParseAndMatch(t *testing.T) {
	cases := []struct {
		expr  string
		when  time.Time
		happy bool
	}{
		{"0 * * * *", at(9, 0), true},
		{"0 * * * *", at(9, 1), false},
		{"*/15 * * * *", at(9, 45), true},
		{"*/15 * * * *", at(9, 46), false},
		{"0 4 * * *", at(4, 0), true},
		{"0 4 * * *", at(5, 0), false},
		{"30 2,14 * * *", at(14, 30), true},
		{"30 2,14 * * *", at(13, 30), false},
	}
	for _, c := range cases {
		spec, err := Parse(c.expr)
		if err != nil {
			t.Fatalf("%q 解析失败: %v", c.expr, err)
		}
		if got := spec.Match(c.when); got != c.happy {
			t.Fatalf("%q 在 %s 期望 %v 实际 %v", c.expr, c.when.Format("15:04"), c.happy, got)
		}
	}
}

func TestParseRejectsBadExpr(t *testing.T) {
	for _, bad := range []string{"", "* * * *", "60 * * * *", "* 25 * * *", "a b c d e", "@daily"} {
		if _, err := Parse(bad); err == nil {
			t.Fatalf("%q 应报错", bad)
		}
	}
}

func TestDayOfWeekOrDayOfMonth(t *testing.T) {
	spec, err := Parse("0 0 1 * 1") // 每月 1 号或每周一
	if err != nil {
		t.Fatal(err)
	}
	monday := time.Date(2026, 11, 16, 0, 0, 0, 0, time.Local)
	if !spec.Match(monday) {
		t.Fatal("周一应命中")
	}
	first := time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local)
	if !spec.Match(first) {
		t.Fatal("1 号应命中")
	}
}
