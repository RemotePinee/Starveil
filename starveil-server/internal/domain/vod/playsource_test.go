package vod

import "testing"

func TestParsePlaySourcesTwoSources(t *testing.T) {
	from := "m3u8$$$mp4"
	urls := "第1集$https://a/1.m3u8#第2集$https://a/2.m3u8$$$正片$https://b/1.mp4"

	got := ParsePlaySources(from, urls)
	if len(got) != 2 {
		t.Fatalf("期望 2 个播放源，实际 %d", len(got))
	}
	if got[0].From != "m3u8" || len(got[0].Episodes) != 2 {
		t.Fatalf("第一个源解析不符: %+v", got[0])
	}
	if got[0].Episodes[1].Title != "第2集" || got[0].Episodes[1].URL != "https://a/2.m3u8" {
		t.Fatalf("第二集解析不符: %+v", got[0].Episodes[1])
	}
	if got[1].From != "mp4" || got[1].Episodes[0].Title != "正片" {
		t.Fatalf("第二个源解析不符: %+v", got[1])
	}
	// 集号在每个源内从 1 开始连续编号
	if got[1].Episodes[0].Number != 1 {
		t.Fatalf("集号应从 1 开始: %+v", got[1].Episodes[0])
	}
}

func TestParsePlaySourcesMissingName(t *testing.T) {
	// 只有地址没有集名时，整条当地址，集名留空由上层兜底
	got := ParsePlaySources("m3u8", "https://a/1.m3u8#https://a/2.m3u8")
	if len(got) != 1 || len(got[0].Episodes) != 2 {
		t.Fatalf("解析结果不符: %+v", got)
	}
	if got[0].Episodes[0].URL != "https://a/1.m3u8" || got[0].Episodes[0].Title != "" {
		t.Fatalf("无集名时应整条当地址: %+v", got[0].Episodes[0])
	}
}

func TestParsePlaySourcesURLContainsDollar(t *testing.T) {
	// 地址里出现 `$` 时只按第一个 `$` 拆
	got := ParsePlaySources("m3u8", "第1集$https://a/1.m3u8?sign=$abc")
	if len(got) != 1 {
		t.Fatalf("解析结果不符: %+v", got)
	}
	if got[0].Episodes[0].URL != "https://a/1.m3u8?sign=$abc" {
		t.Fatalf("地址被截断: %q", got[0].Episodes[0].URL)
	}
}

func TestParsePlaySourcesEmptyInput(t *testing.T) {
	// 真正没有地址时才返回空
	for _, c := range []struct{ from, urls string }{
		{"", ""},
		{"m3u8", ""},
		{"m3u8", "$$$"},
		{"m3u8", "#"},
		{"m3u8", "第1集$"}, // 只有集名没有地址，视为无效
	} {
		if got := ParsePlaySources(c.from, c.urls); len(got) != 0 {
			t.Fatalf("from=%q urls=%q 应返回空，实际 %+v", c.from, c.urls, got)
		}
	}
}

func TestParsePlaySourcesFromMissing(t *testing.T) {
	// from 为空但地址存在：保留数据，源名留空。
	// 不编「线路1」——那会把「源站没给标签」藏成一个假标识，
	// 之后永远匹配不到 vodplayer 配置。显示名由客户端兜底。
	got := ParsePlaySources("", "第1集$https://a/1.m3u8")
	if len(got) != 1 || got[0].From != "" {
		t.Fatalf("应保留数据且源名为空: %+v", got)
	}
}

func TestParsePlaySourcesTrailingSeparators(t *testing.T) {
	// 资源站常见：结尾多一个 `#` 或 `$$$`
	got := ParsePlaySources("m3u8$$$", "第1集$https://a/1.m3u8#")
	if len(got) != 1 || len(got[0].Episodes) != 1 {
		t.Fatalf("尾部空段应被丢弃: %+v", got)
	}
}

func TestParsePlaySourcesNameFallback(t *testing.T) {
	// from 比 urls 分组少时，多出来的分组源名留空（不编「线路N」）
	got := ParsePlaySources("m3u8", "第1集$https://a/1.m3u8$$$第1集$https://b/1.mp4")
	if len(got) != 2 {
		t.Fatalf("期望 2 个源，实际 %d", len(got))
	}
	if got[0].From != "m3u8" || got[1].From != "" {
		t.Fatalf("首源应为 m3u8、多出的分组源名为空，实际 %q / %q", got[0].From, got[1].From)
	}
}
