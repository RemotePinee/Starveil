package mysql

import (
	"reflect"
	"strings"
	"testing"
)

// 弹幕列表的 SQL 形状。这里断言的是"翻页不会重复/漏条"的几个前提，
// 它们都是肉眼改坏、跑单测也看不出来的那种：参数顺序错一位照样能执行，
// 只是把 after_id 当成 limit。
func TestDanmakuListSQLUsesKeyset(t *testing.T) {
	in := DanmakuSend{VodID: 7, SID: 2, NID: 5, AccountID: 42, Limit: 50, AfterTime: 12.5, AfterID: 7001}
	query, args := danmakuListSQL(in)

	cases := []struct {
		name  string
		check func() bool
	}{
		{"排序键必须显式写两列", func() bool {
			return strings.Contains(query, "ORDER BY danmaku_time, danmaku_id")
		}},
		{"缺 keyset 条件", func() bool {
			return strings.Contains(query, "(danmaku_time > ? OR (danmaku_time = ? AND danmaku_id > ?))")
		}},
		{"不允许 offset 分页（新弹幕会让边界漂移）", func() bool {
			return !strings.Contains(query, "OFFSET")
		}},
		{"必须按 vod_sid 过滤（同剧多线路会串集）", func() bool {
			return strings.Contains(query, "vod_sid = ?")
		}},
	}
	for _, c := range cases {
		if !c.check() {
			t.Fatalf("%s，实际 SQL:\n%s", c.name, query)
		}
	}

	// 参数顺序必须与占位符出现顺序一致：定位三个 → 可见性账号 → keyset 三段 → limit。
	want := []any{7, 2, 5, int64(42), 12.5, 12.5, int64(7001), 50}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("参数顺序错位，得到 %#v，期望 %#v", args, want)
	}
}

// 计数与列表共用同一段可见性条件：各写一份时会出现"列表里有我那条待审的、
// 总数说没有"，用户看到的是「共 0 条」下面挂着自己的弹幕。
func TestDanmakuCountSharesVisibility(t *testing.T) {
	cond, args := danmakuEpisodeWhere(DanmakuSend{VodID: 7, SID: 1, NID: 0, AccountID: 9})
	if !strings.Contains(cond, danmakuVisibleSQL) {
		t.Fatalf("FROM 子句没有复用 danmakuVisibleSQL:\n%s", cond)
	}
	want := []any{7, 1, 0, int64(9)}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("WHERE 参数顺序错位：%#v", args)
	}
}

// 写入语句的列清单是幂等的全部依赖：漏 client_msg_id 就没有去重键，
// 漏 vod_sid 就串集，漏 user_name 后台审核全是「无名氏」，漏 danmaku_ip 追不到人，
// 漏 danmaku_type 则顶部/底部弹幕永远退回滚动（客户端发的档位被列默认值吃掉）。
func TestDanmakuInsertSQLKeepsAuditColumns(t *testing.T) {
	for _, col := range []string{
		"vod_sid", "user_name", "client_msg_id", "danmaku_ip", "danmaku_status",
		"danmaku_type",
		"COALESCE((SELECT username FROM account", "ON DUPLICATE KEY UPDATE",
	} {
		if !strings.Contains(danmakuInsertSQL, col) {
			t.Fatalf("写入语句缺少 %q:\n%s", col, danmakuInsertSQL)
		}
	}
}

// 非法颜色必须落回默认白：列里出现 "#fff" 这种半截值，播放器画出来是一层白影。
func TestDanmakuColorOrDefault(t *testing.T) {
	cases := []struct{ in, want string }{
		{"#FF6600", "#FF6600"},
		{"#80FF0000", "#80FF0000"},
		{"", "#FFFFFF"},
		{"#FFF", "#FFFFFF"},
		{"FF6600", "#FFFFFF"},
		{"#GGGGGG", "#GGGGGG"}, // 只按长度把关，十六进制的严格校验在 transport 层
	}
	for _, c := range cases {
		if got := danmakuColorOrDefault(c.in); got != c.want {
			t.Fatalf("danmakuColorOrDefault(%q) = %q，期望 %q", c.in, got, c.want)
		}
	}
}

// 类型越界必须落回滚动：写进 TINYINT 的 3 客户端不认识，要么当滚动画、
// 要么整条不画——后者看起来就是「弹幕丢了」，比按滚动发出去更糟。
func TestDanmakuTypeOrScroll(t *testing.T) {
	cases := []struct{ in, want int }{
		{DanmakuTypeScroll, DanmakuTypeScroll},
		{DanmakuTypeTop, DanmakuTypeTop},
		{DanmakuTypeBottom, DanmakuTypeBottom},
		{3, DanmakuTypeScroll},
		{-1, DanmakuTypeScroll},
	}
	for _, c := range cases {
		if got := danmakuTypeOrScroll(c.in); got != c.want {
			t.Fatalf("danmakuTypeOrScroll(%d) = %d，期望 %d", c.in, got, c.want)
		}
	}
}
