package vod

import "testing"

func TestSourcePlayKind(t *testing.T) {
	cases := []struct {
		name string
		src  Source
		ep   Episode
		want PlayKind
	}{
		{
			name: "配置要解析且填了解析地址",
			src:  Source{HasPlayer: true, NeedParse: 1, ParseURL: "https://jx.example.com/?url="},
			ep:   Episode{URL: "https://cdn.example.com/a.m3u8"},
			want: PlayKindParse,
		},
		{
			name: "两种接口都配时 Web 优先网页型",
			src: Source{
				HasPlayer: true, NeedParse: 1,
				ParseURL:     "https://web.example.com/?url=",
				ParseJSONURL: "https://api.example.com/jx.php?url=",
			},
			ep:   Episode{URL: "https://cdn.example.com/a.m3u8"},
			want: PlayKindParse,
		},
		{
			name: "只配了 JSON 接口",
			src:  Source{HasPlayer: true, NeedParse: 1, ParseJSONURL: "https://api.example.com/jx.php?url="},
			ep:   Episode{URL: "https://cdn.example.com/a.m3u8"},
			want: PlayKindJSON,
		},
		{
			name: "JSON 型解析接口不进 iframe，Web 端明确不支持",
			src:  Source{HasPlayer: true, NeedParse: 1, ParseURL: "https://api.example.com/json.php?url="},
			ep:   Episode{URL: "https://cdn.example.com/a.m3u8"},
			want: PlayKindJSON,
		},
		{
			name: "带 .. 标记的 JSON 解析接口同样识别",
			src:  Source{HasPlayer: true, NeedParse: 1, ParseURL: "https://api.example.com/?..url..="},
			ep:   Episode{URL: "https://cdn.example.com/a.m3u8"},
			want: PlayKindJSON,
		},
		{
			name: "要解析但没填解析地址，退回按地址判定",
			src:  Source{HasPlayer: true, NeedParse: 1},
			ep:   Episode{URL: "https://cdn.example.com/a.m3u8"},
			want: PlayKindDirect,
		},
		{
			name: "配置关掉解析，直链直接播",
			src:  Source{HasPlayer: true, NeedParse: 0},
			ep:   Episode{URL: "https://cdn.example.com/a.mp4?sign=1&t=2"},
			want: PlayKindDirect,
		},
		{
			name: "没配置时网页地址按页面嵌入",
			src:  Source{},
			ep:   Episode{URL: "https://v.example.com/player?id=1"},
			want: PlayKindPage,
		},
		{
			name: "付费墙锁着没有地址",
			src:  Source{HasPlayer: true, NeedParse: 1, ParseURL: "https://jx.example.com/?url="},
			ep:   Episode{URL: "", Locked: true},
			want: PlayKindExternal,
		},
		{
			name: "只有空白的地址也算没有",
			src:  Source{},
			ep:   Episode{URL: "   "},
			want: PlayKindExternal,
		},
		{
			name: "扩展名大小写不敏感",
			src:  Source{},
			ep:   Episode{URL: "https://cdn.example.com/A.M3U8"},
			want: PlayKindDirect,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.src.PlayKind(c.ep); got != c.want {
				t.Fatalf("期望 %s，实际 %s", c.want, got)
			}
		})
	}
}

func TestParsePlayURL(t *testing.T) {
	src := Source{ParseURL: "https://jx.example.com/?url="}

	if got := src.ParsePlayURL(Episode{URL: "https://cdn.example.com/a.m3u8"}); got != "https://jx.example.com/?url=https://cdn.example.com/a.m3u8" {
		t.Fatalf("普通地址不应被编码: %q", got)
	}
	// 带 & 的地址必须编码，否则会被解析站当成自己的参数
	got := src.ParsePlayURL(Episode{URL: "https://cdn.example.com/a.m3u8?sign=1&t=2"})
	if got != "https://jx.example.com/?url=https%3A%2F%2Fcdn.example.com%2Fa.m3u8%3Fsign%3D1%26t%3D2" {
		t.Fatalf("带 & 的地址应编码: %q", got)
	}
	if got := (Source{}).ParsePlayURL(Episode{URL: "x"}); got != "" {
		t.Fatalf("没配解析地址应返回空串: %q", got)
	}
}
