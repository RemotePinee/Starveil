package log

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

// TestHostOnly 覆盖日志脱敏：采集/播放地址带签名，日志里只能出现 host。
func TestHostOnly(t *testing.T) {
	cases := map[string]string{
		"":                                   "",
		"https://cdn.example.com/a/b.m3u8?x": "cdn.example.com",
		"http://1.2.3.4:8080/p":              "1.2.3.4:8080",
		"https://":                           "<无 host>",
		"cdn.example.com/a":                  "cdn.example.com",
	}
	for raw, want := range cases {
		if got := HostOnly(raw); got != want {
			t.Fatalf("%q 期望 %q 实际 %q", raw, want, got)
		}
	}
}

// TestFromFallsBackToDefault：没有注入 logger 的调用方（测试、工具）
// 必须拿得到一个可用 logger，而不是 nil 触发 panic。
func TestFromFallsBackToDefault(t *testing.T) {
	if From(context.Background()) == nil {
		t.Fatal("无 logger 的 ctx 应回落到 slog.Default")
	}
	l := slog.New(slog.NewTextHandler(io.Discard, nil))
	if got := From(Into(context.Background(), l)); got != l {
		t.Fatal("注入的 logger 未生效")
	}
}
