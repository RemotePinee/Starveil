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

// TestDayFieldUnrestricted 是"每天都跑"问题的回归用例。
//
// 之前的实现把 `*` 展开成全集后无条件 `domHit || dowHit`，下面每一条
// 带 `*` 的表达式都会恒真：`0 3 * * 1` 变成天天 03:00 跑。
func TestDayFieldUnrestricted(t *testing.T) {
	day := func(y int, m time.Month, d, hour int) time.Time {
		return time.Date(y, m, d, hour, 0, 0, 0, time.Local)
	}
	cases := []struct {
		name string
		expr string
		when time.Time
		want bool
	}{
		{"只周一-周一命中", "0 3 * * 1", day(2026, 11, 16, 3), true},
		{"只周一-周二不命中", "0 3 * * 1", day(2026, 11, 17, 3), false},
		{"只周一-周一但钟点不对", "0 3 * * 1", day(2026, 11, 16, 4), false},
		{"只 1 号-1 号命中", "0 2 1 * *", day(2026, 12, 1, 2), true},
		{"只 1 号-2 号不命中", "0 2 1 * *", day(2026, 12, 2, 2), false},
		{"只周日-周日命中", "0 0 * * 0", day(2026, 11, 15, 0), true},
		{"只周日-周一不命中", "0 0 * * 0", day(2026, 11, 16, 0), false},
		{"每天-周日", "0 4 * * *", day(2026, 11, 15, 4), true},
		{"每天-周一", "0 4 * * *", day(2026, 11, 16, 4), true},
		{"每天-周三", "0 4 * * *", day(2026, 11, 18, 4), true},
		{"每天-钟点不对", "0 4 * * *", day(2026, 11, 18, 5), false},
	}
	for _, c := range cases {
		spec, err := Parse(c.expr)
		if err != nil {
			t.Fatalf("%q 解析失败: %v", c.expr, err)
		}
		if got := spec.Match(c.when); got != c.want {
			t.Fatalf("%s: %q 在 %s 期望 %v 实际 %v",
				c.name, c.expr, c.when.Format("2006-01-02 15:04 Mon"), c.want, got)
		}
	}
}
