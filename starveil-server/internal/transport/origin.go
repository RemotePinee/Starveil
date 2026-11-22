package transport

import (
	"net/http"
	"net/url"
	"strings"
)

// browserCrossSiteWrite 判断写请求是否来自跨站浏览器上下文。
//
// C 端没有 CSRF 双提交（历史客户端只发 Cookie），SameSite=Lax 是第一道闸；
// 这里再用浏览器强制写入的 Origin / Sec-Fetch-Site 做第二道：
//   - 有 Origin：scheme + host 必须与当前请求一致；
//   - 无 Origin 但有 Sec-Fetch-Site：只接受 same-origin / none；
//   - 两者都没有：视为 curl、Android OkHttp 等非浏览器客户端，放行，兼容旧调用。
//
// 只检查非安全方法；GET/HEAD/OPTIONS 不触发。写接口本身仍然各自做鉴权。
func browserCrossSiteWrite(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	}

	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil {
			return true
		}
		wantScheme := requestScheme(r)
		if !strings.EqualFold(u.Scheme, wantScheme) {
			return true
		}
		return !sameOriginHost(u.Host, r.Host, wantScheme)
	}

	if site := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); site != "" {
		return site != "same-origin" && site != "none"
	}
	return false
}

// requestScheme 取浏览器实际使用的协议；反代通过 X-Forwarded-Proto 告知。
func requestScheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	proto := strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0])
	if strings.EqualFold(proto, "https") {
		return "https"
	}
	return "http"
}

// sameOriginHost 比较 host[:port]；浏览器 Origin 会省略默认端口。
func sameOriginHost(a, b, scheme string) bool {
	if strings.EqualFold(a, b) {
		return true
	}
	defaultPort := ":80"
	if scheme == "https" {
		defaultPort = ":443"
	}
	return strings.EqualFold(strings.TrimSuffix(a, defaultPort), strings.TrimSuffix(b, defaultPort))
}
