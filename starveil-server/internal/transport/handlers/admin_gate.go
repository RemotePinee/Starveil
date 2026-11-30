package handlers

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/admin"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// sessionInfo 返回当前会话是否有效及过期时间（前端据此区分"掉线"与"存储故障"）。
//
// 同时返回 username：前端只用它做显示；写操作的 operator 仍由服务端会话决定。
func (a *AdminRouter) sessionInfo(w http.ResponseWriter, r *http.Request) {
	if err := a.auth.Authorize(r.Context(), sessionToken(r)); err != nil {
		transport.Fail(w, apierr.Unauthorized)
		return
	}
	out := map[string]any{"ok": true}
	if user, err := a.auth.SessionAdmin(r.Context(), sessionToken(r)); err == nil {
		out["admin_id"] = user.ID
		out["username"] = user.Username
	}
	transport.OK(w, out)
}

// operatorKey 把服务端解析出的管理员用户名挂在 ctx 上，写操作 handler 直接取。
type operatorKey struct{}

// adminIDKey 把管理员 id 也挂到 ctx，成本计量与审计用它归属到人。
type adminIDKey struct{}

// withOperator 用会话反查用户名；失败不阻断（handler 会拿到空串，审计仍记 id）。
func (a *AdminRouter) withOperator(r *http.Request) *http.Request {
	user, err := a.auth.SessionAdmin(r.Context(), sessionToken(r))
	if err != nil {
		return r
	}
	ctx := context.WithValue(r.Context(), adminIDKey{}, int64(user.ID))
	if user.Username != "" {
		ctx = context.WithValue(ctx, operatorKey{}, user.Username)
	}
	return r.WithContext(ctx)
}

// operatorFrom 返回服务端认定的操作人；客户端传来的 operator 一律忽略。
func operatorFrom(r *http.Request) string {
	name, _ := r.Context().Value(operatorKey{}).(string)
	return name
}

// adminIDFrom 返回服务端会话里的管理员 id；取不到为 0。
func adminIDFrom(r *http.Request) int64 {
	id, _ := r.Context().Value(adminIDKey{}).(int64)
	return id
}

func (a *AdminRouter) audit(r *http.Request, action, target, result string) {
	entry := admin.AuditEntry{
		Action: action, Target: target, Result: result,
		IP: clientIP(r), UserAgent: r.UserAgent(),
	}
	// 审计必须落到具体管理员：只记"有人改过"等于事后无从追责。
	if id, err := a.auth.SessionAdminID(r.Context(), sessionToken(r)); err == nil {
		entry.AdminID = id
	} else {
		a.log.Warn("审计取管理员 id 失败",
			slog.String("err", err.Error()), slog.String("action", action))
	}
	if err := a.auth.Audit(r.Context(), entry); err != nil {
		a.log.Warn("admin audit failed", slog.String("err", err.Error()), slog.String("action", action))
	}
}

// statusRecorder 记录 handler 写出的状态码，用于审计结果判定。
type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// result 把状态码翻译成审计结果。
func (s *statusRecorder) result() string {
	if s.status >= 400 {
		return "rejected"
	}
	return "ok"
}

// isHTTPS 判断请求是否经由 TLS（含反代终止 TLS 的情况）。
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// splitAdminPath 把 home/blocks/12 拆成 ("home/blocks", "12")。
func splitAdminPath(path string) (resource, id string) {
	i := strings.LastIndex(path, "/")
	if i < 0 {
		return path, ""
	}
	if last := path[i+1:]; atoiDigits(last) > 0 {
		return path[:i], last
	}
	return path, ""
}

// atoiDigits 只接受纯数字，避免 "-1" / "1e3" 这类奇怪 id 进 SQL。
func atoiDigits(s string) int {
	if s == "" {
		return -1
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return -1
		}
		n = n*10 + int(c-'0')
	}
	return n
}

// clientIP 取真实客户端地址；唯一实现在 transport.ClientIP。
//
// 原先这里另有一份"截到最后一个冒号"的实现，对 IPv6 的处理与 transport 那份
// 不一致，会出现"审计记一个地址、登录频控记另一个"。合并后两边永远同源。
func clientIP(r *http.Request) string { return transport.ClientIP(r) }

// whoami 返回当前会话的管理员 id 与用户名：后台合并/拆分把它作为 operator。
func (a *AdminRouter) whoami(w http.ResponseWriter, r *http.Request) {
	user, err := a.auth.SessionAdmin(r.Context(), sessionToken(r))
	if err != nil {
		transport.Fail(w, apierr.Unauthorized)
		return
	}
	transport.OK(w, map[string]any{"admin_id": user.ID, "username": user.Username})
}
