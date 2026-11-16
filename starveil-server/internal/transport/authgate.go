package transport

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
	"github.com/RemotePinee/starveil-server/internal/service"
)

// AuthGate 在进 handler 之前拦掉已被频控的登录 / 注册请求。
//
// 为什么门在 HTTP 层而不是 handler 里：口令哈希是 PBKDF2 10 万次迭代，
// 被拒的请求也必须**在解析口令之前**返回，否则攻击者照样能用错误请求
// 把 CPU 打满——这就是同一条 DoS 通道换个入口。
//
// 与 service 层的分工：这里只读计数（Allow），拒绝时给 429；
// 计数的写入（失败 +1、成功清零）留在 service，保证"业务层调一次登录"
// 和"HTTP 层调一次登录"记账一致，不会双重计数。
type AuthGate struct {
	lim *ratelimit.Limiter
}

// NewAuthGate 构造预检门。
func NewAuthGate(lim *ratelimit.Limiter) *AuthGate { return &AuthGate{lim: lim} }

// Middleware 包装分发器；只对 v1.auth 的登录/注册生效。
func (g *AuthGate) Middleware(next http.Handler) http.Handler {
	if g == nil || !g.lim.Ready() {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if wait := g.blocked(r); wait > 0 {
			writeThrottled(w, r, wait)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// blocked 返回还需等待的时长（0 表示放行并可继续）。
func (g *AuthGate) blocked(r *http.Request) time.Duration {
	action := authAction(r.Method, r.URL.Path)
	if action == "" {
		return 0
	}
	rules := g.rules(r, action)
	wait, err := g.lim.Allow(r.Context(), rules...)
	if err != nil {
		// 频控读不出来时放行：业务层还会再查一次，并把存储故障如实报 500；
		// 在这里直接拒绝会把"数据库抖动"变成"全站登录不可用"。
		applog.From(r.Context()).Warn("登录频控预检失败，按放行处理", "err", err.Error())
		return 0
	}
	return wait
}

// rules 按动作挑维度：登录要 IP + 用户名，注册只看 IP。
func (g *AuthGate) rules(r *http.Request, action string) []ratelimit.Rule {
	ip := clientIP(r)
	if action == "register" {
		return service.RegisterRules(ip)
	}
	// ParseForm 的结果会被 handler 复用（r.PostForm 缓存），不会二次读 body。
	_ = r.ParseForm()
	return service.LoginRules(ip, r.PostFormValue("user_name"))
}

// authAction 从路径里取出 v1.auth 的动作，只认登录与注册。
func authAction(method, path string) string {
	if method != http.MethodPost {
		return ""
	}
	rest, ok := strings.CutPrefix(path, APIPrefix)
	if !ok {
		return ""
	}
	action, ok := strings.CutPrefix(strings.Trim(rest, "/"), "v1.auth/")
	if !ok {
		return ""
	}
	if action == "login" || action == "register" {
		return action
	}
	return ""
}

// writeThrottled 输出 429 壳，并用 Retry-After 告知还要等多久。
func writeThrottled(w http.ResponseWriter, r *http.Request, wait time.Duration) {
	secs := int(wait.Seconds())
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	applog.From(r.Context()).Warn("登录被频控拦截",
		"ip", clientIP(r), "path", r.URL.Path, "retry_after", secs)
	FailMsg(w, apierr.TooManyRequests, apierr.TooManyRequests.Message())
}
