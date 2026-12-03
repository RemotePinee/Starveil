package transport

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
)

// RequestIDHeader 与网关约定：上游有就复用，没有就生成。
const RequestIDHeader = "X-Request-Id"

type ridKey struct{}

// RequestID 给每个请求挂一个 id，并回写到响应头，方便与访问日志对齐。
func RequestID(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rid := strings.TrimSpace(r.Header.Get(RequestIDHeader))
		if rid == "" || len(rid) > 64 {
			rid = newRequestID()
		}
		w.Header().Set(RequestIDHeader, rid)
		ctx := context.WithValue(r.Context(), ridKey{}, rid)
		ctx = applog.Into(ctx, applog.From(ctx).With(slog.String("request_id", rid)))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequestIDFrom 取当前请求 id（日志里用）。
func RequestIDFrom(ctx context.Context) string {
	if v, ok := ctx.Value(ridKey{}).(string); ok {
		return v
	}
	return ""
}

func newRequestID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		// 随机源不可用时退回时间戳：id 只用于对齐日志，不承担安全职责。
		return "t" + time.Now().UTC().Format("20060102T150405.000")
	}
	return hex.EncodeToString(b[:])
}

// Recover 把 panic 变成 500 壳，并记录堆栈到日志（不返回给客户端）。
func Recover(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if v := recover(); v != nil {
					logger.Error("panic",
						slog.Any("panic", v),
						slog.String("path", r.URL.Path),
						slog.String("request_id", RequestIDFrom(r.Context())),
						slog.String("stack", string(debug.Stack())),
					)
					Fail(w, apierr.Internal)
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

// SecurityHeaders 加一组保守的响应头。
//
// 不含 HSTS：本项目绝大多数部署是 HTTP 内网反代，HSTS 会把人锁在 https 上。
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-site")
		next.ServeHTTP(w, r)
	})
}

// BodyLimit 限制请求体大小，超限由 MaxBytesReader 直接断流。
//
// bypass 前缀给上传接口用：http.MaxBytesReader 是嵌套语义，外层的 1 MiB
// 会先把 12 MiB 的上传截断，内层再放宽也没用。这些路径自己的 handler
// 用更贴合业务的上限（见 admin_upload 与 account_task 的 uploadWithdraw）。
func BodyLimit(limit int64, bypass ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil && limit > 0 && !hasAnyPrefix(r.URL.Path, bypass) {
				r.Body = http.MaxBytesReader(w, r.Body, limit)
			}
			next.ServeHTTP(w, r)
		})
	}
}

// hasAnyPrefix 判断路径是否以任一前缀开头（前缀为空视为不匹配）。
func hasAnyPrefix(path string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if prefix != "" && strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

// Timeout 给每个请求挂 context 截止时间，避免慢查询无限占用（流式 SSE 入口通过 bypass 放行）。
func Timeout(d time.Duration, bypass ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if d <= 0 || hasAnyPrefix(r.URL.Path, bypass) {
				next.ServeHTTP(w, r)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), d)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// statusRecorder 记录状态码供访问日志使用。
type statusRecorder struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusRecorder) Write(p []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	n, err := s.ResponseWriter.Write(p)
	s.bytes += n
	return n, err
}

// Flush 必须委托底层：SSE handler 会断言 http.Flusher，中间件包一层后
// 断言失败会让整个流式接口直接 500（单测的 recorder 自带 Flush 暴露不了）。
func (s *statusRecorder) Flush() {
	if f, ok := s.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Unwrap 让 http.NewResponseController 能拿到底层 writer。
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// AccessLog 打一条结构化访问日志。
//
// 只记 path，不记 query：查询串里有 `user_pwd`（找回密码是 GET 带密码）与播放签名，
// 落盘就是泄漏。需要排查时用 request_id 对齐上游。
func AccessLog(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			rec := &statusRecorder{ResponseWriter: w}
			next.ServeHTTP(rec, r)
			if rec.status == 0 {
				rec.status = http.StatusOK
			}
			logger.Info("http",
				slog.String("method", r.Method),
				slog.String("path", r.URL.Path),
				slog.Int("status", rec.status),
				slog.Int("bytes", rec.bytes),
				slog.Duration("dur", time.Since(start)),
				slog.String("request_id", RequestIDFrom(r.Context())),
				slog.String("ip", clientIP(r)),
			)
		})
	}
}

// clientIP 取真实客户端地址；唯一实现在 ClientIP。
//
// 代理场景由 RealIP 中间件先改写 RemoteAddr，所以这里不必再看转发头。
func clientIP(r *http.Request) string { return ClientIP(r) }

// Chain 按书写顺序从外到内套中间件。
func Chain(h http.Handler, mws ...func(http.Handler) http.Handler) http.Handler {
	for i := len(mws) - 1; i >= 0; i-- {
		h = mws[i](h)
	}
	return h
}
