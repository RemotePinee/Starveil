// Package log 是服务端唯一的日志出口。
//
// 与客户端 PlayerLog 同一思路：**只有这一层能调 slog**，其它包一律通过本包拿 logger，
// 这样"上线关调试日志 / 脱敏播放地址 / 统一字段名"改一处就生效。
package log

import (
	"context"
	"log/slog"
	"os"
	"strings"
)

type ctxKey struct{}

// New 构建 JSON 结构化 logger；prod 用自己的 HandlerOptions 关掉源码位置，减少体积与泄露。
func New(level string) *slog.Logger {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "warn":
		lv = slog.LevelWarn
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelInfo
	}
	h := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: lv})
	return slog.New(h)
}

// Into 把 logger 放进 context，供下游取用。
func Into(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

// From 取 context 里的 logger；没有就退回 slog.Default（测试里常见）。
func From(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(ctxKey{}).(*slog.Logger); ok && l != nil {
		return l
	}
	return slog.Default()
}

// HostOnly 把完整 URL 压成 host，日志里绝不打带签名的播放地址（同客户端 PlayerLog.hostOf）。
func HostOnly(raw string) string {
	if raw == "" {
		return ""
	}
	s := raw
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return "<无 host>"
	}
	return s
}
