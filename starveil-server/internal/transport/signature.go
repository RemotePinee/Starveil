package transport

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
)

const (
	// signatureWindowSec 是接口签名的时间容差（±5 分钟），兼顾轻度时钟漂移与防重放。
	signatureWindowSec = 300
	signatureHexLen    = 64
)

// SignatureGate 对客户端 `/api/v1.*` 请求做无条件强制 HMAC-SHA256 签名校验。
//
// 规则：
//   - 非 `/api/` 路径（健康检查、后台 `/admin/api/`、静态资源、SEO/播放页）直接放行；
//   - 明确登记的外部回调与公开分发清单（支付回调/回跳、广告 SSV、iOS 软件源/OTA 清单）放行；
//   - 同源 Web 浏览器请求（严格匹配 Origin / Referer / Sec-Fetch-Site: same-origin）放行，
//     避免把签名密钥写进前端 JS 源码；
//   - 其余所有客户端请求无条件校验 `apikey = hex(HMAC-SHA256(secret, keytime+"\n"+METHOD+"\n"+path))`
//     与 `|now - keytime| <= 300s`；未配置 secret 时同样 fail-closed 返回 403。
type SignatureGate struct {
	secret string
	now    func() time.Time
}

// NewSignatureGate 构造强制接口签名门。
func NewSignatureGate(secret string) *SignatureGate {
	return &SignatureGate{
		secret: strings.TrimSpace(secret),
		now:    time.Now,
	}
}

// WithClock 替换时钟供单测覆盖时间窗边界。
func (g *SignatureGate) WithClock(fn func() time.Time) *SignatureGate {
	if fn != nil {
		g.now = fn
	}
	return g
}

// SignRequest 计算规范串 `<keytime>\n<UPPERCASE_METHOD>\n<PATH>` 的 64 位小写 HMAC-SHA256。
func SignRequest(secret, method, reqPath string, keytime int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(strconv.FormatInt(keytime, 10)))
	_, _ = mac.Write([]byte("\n"))
	_, _ = mac.Write([]byte(strings.ToUpper(method)))
	_, _ = mac.Write([]byte("\n"))
	_, _ = mac.Write([]byte(reqPath))
	return hex.EncodeToString(mac.Sum(nil))
}

// Middleware 包装 HTTP 处理器，对 `/api/` 链路执行强制签名门。
func (g *SignatureGate) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, APIPrefix) {
			next.ServeHTTP(w, r)
			return
		}
		if isSignatureExempt(r.Method, r.URL.Path) || isSameOriginBrowser(r) {
			next.ServeHTTP(w, r)
			return
		}
		if msg := g.verify(r); msg != "" {
			applog.From(r.Context()).Warn("接口签名校验失败",
				"ip", clientIP(r), "method", r.Method, "path", r.URL.Path, "reason", msg)
			// 返回 403 而非 401：401 会触发客户端全局弹登录框，签名失败不是登录态过期。
			FailMsg(w, apierr.Forbidden, msg)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (g *SignatureGate) verify(r *http.Request) string {
	if g == nil || g.secret == "" {
		return "接口签名未配置"
	}
	q := r.URL.Query()
	rawKey := strings.TrimSpace(q.Get("apikey"))
	rawTime := strings.TrimSpace(q.Get("keytime"))
	if rawKey == "" || rawTime == "" {
		return "缺少接口签名"
	}
	ts, err := strconv.ParseInt(rawTime, 10, 64)
	if err != nil || ts <= 0 {
		return "接口签名时间戳非法"
	}
	diff := g.now().Unix() - ts
	if diff < -signatureWindowSec || diff > signatureWindowSec {
		return "接口签名已过期"
	}
	if len(rawKey) != signatureHexLen {
		return "接口签名校验失败"
	}
	want := SignRequest(g.secret, r.Method, r.URL.Path, ts)
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(rawKey)), []byte(want)) != 1 {
		return "接口签名校验失败"
	}
	return ""
}

// isSignatureExempt 是不可走客户端 HMAC 签名的外部回调与公开分发清单白名单。
func isSignatureExempt(method, reqPath string) bool {
	m := strings.ToUpper(method)
	switch reqPath {
	case "/api/v1.Payment/notify", "/api/v1.ad/ssv":
		return m == http.MethodGet || m == http.MethodPost
	case "/api/v1.Payment/return", "/api/v1.user/pay",
		"/api/v1.main/iosSource.json", "/api/v1.main/iosManifest.plist":
		return m == http.MethodGet
	default:
		return false
	}
}

// isSameOriginBrowser 判断请求是否来自同源 Web 浏览器页面。
//
// 必须同时满足：
//  1. 已携带的所有浏览器来源头（Origin / Referer / Sec-Fetch-Site）均严格同源；
//  2. 至少携带其中一项正向同源信号（裸 curl 与原生客户端都不满足，必须走 HMAC 签名）。
func isSameOriginBrowser(r *http.Request) bool {
	wantScheme := requestScheme(r)
	hasSignal := false

	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		if !isSameOriginURL(origin, r.Host, wantScheme) {
			return false
		}
		hasSignal = true
	}
	if referer := strings.TrimSpace(r.Header.Get("Referer")); referer != "" {
		if !isSameOriginURL(referer, r.Host, wantScheme) {
			return false
		}
		hasSignal = true
	}
	if site := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); site != "" {
		if site != "same-origin" {
			return false
		}
		hasSignal = true
	}
	return hasSignal
}

func isSameOriginURL(rawURL, reqHost, wantScheme string) bool {
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil {
		return false
	}
	return strings.EqualFold(u.Scheme, wantScheme) && sameOriginHost(u.Host, reqHost, wantScheme)
}
