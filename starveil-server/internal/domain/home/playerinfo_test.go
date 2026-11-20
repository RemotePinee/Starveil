package home

import "testing"

func TestParsePlayerInfo(t *testing.T) {
	t.Run("空配置只出默认关闭", func(t *testing.T) {
		got := ParsePlayerInfo("")
		if got.Hongguo != "0" || got.Parse2 != "" || got.HongguoMatch != "" {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("裸地址当 parse2", func(t *testing.T) {
		got := ParsePlayerInfo("https://jx.example.com/json?url=")
		if got.Parse2 != "https://jx.example.com/json?url=" || got.Hongguo != "0" {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("完整 JSON 全字段透传", func(t *testing.T) {
		raw := `{"parse2":"https://jx/?url=","features":"m3u8,mp4","issethead":"a.com",` +
			`"headers":"Referer:https://a","hongguo":"1","hongguo_match":"/hongguo/,/cenc/"}`
		got := ParsePlayerInfo(raw)
		if got.Parse2 != "https://jx/?url=" || got.Features != "m3u8,mp4" || got.IsSetHead != "a.com" ||
			got.Headers != "Referer:https://a" || got.Hongguo != "1" || got.HongguoMatch != "/hongguo/,/cenc/" {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("开关只认明确开启", func(t *testing.T) {
		for _, raw := range []string{`{"hongguo":true}`, `{"hongguo":1}`, `{"hongguo":"on"}`} {
			if got := ParsePlayerInfo(raw); got.Hongguo != "1" {
				t.Fatalf("%s → %q", raw, got.Hongguo)
			}
		}
		for _, raw := range []string{`{"hongguo":false}`, `{"hongguo":0}`, `{"hongguo":"maybe"}`} {
			if got := ParsePlayerInfo(raw); got.Hongguo != "0" {
				t.Fatalf("%s → %q", raw, got.Hongguo)
			}
		}
	})

	t.Run("坏 JSON 不炸，按未配置处理", func(t *testing.T) {
		got := ParsePlayerInfo(`{"hongguo":`)
		if got.Hongguo != "0" || got.Parse2 != "" {
			t.Fatalf("got %+v", got)
		}
	})
}

func TestMatchesHongguo(t *testing.T) {
	pi := ParsePlayerInfo(`{"hongguo":"1","hongguo_match":"hema.mnuk.cn/hema/, /cenc/"}`)
	if !pi.MatchesHongguo("https://hema.mnuk.cn/hema/41000396065/1.mp4") {
		t.Fatal("hema 中转地址应命中")
	}
	if pi.MatchesHongguo("https://hema.mnuk.cn/ncat/103549/1.m3u8") {
		t.Fatal("ncat m3u8 不应命中")
	}
	if pi.MatchesHongguo("") {
		t.Fatal("空地址不应命中")
	}
	off := ParsePlayerInfo(`{"hongguo":"0","hongguo_match":"hema.mnuk.cn/hema/"}`)
	if off.MatchesHongguo("https://hema.mnuk.cn/hema/1/1.mp4") {
		t.Fatal("开关关闭时不应命中")
	}
}
