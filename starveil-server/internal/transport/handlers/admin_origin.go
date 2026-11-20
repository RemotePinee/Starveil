package handlers

import (
	"net/http"
	"net/url"
	"strings"
)

// 后台写操作的来源校验。
//
// CSRF 双提交只能挡住"拿不到 CSRF cookie"的跨站表单；同源页面里的 XSS 能读到
// 可读的 CSRF cookie，双提交对它无效。Origin / Sec-Fetch-Site 是浏览器强制写入、
// 页面脚本改不了的头，用它补上"请求是不是从本站发起"这一层。
//
// 缺失两个头时放行：curl、smoke、部署脚本都不是浏览器，没有 Origin，
// 卡在这里会把运维命令全部打死，而它们本来就能直接读 .env。

// unsafeMethod 判断是否需要来源校验（GET/HEAD/OPTIONS 不改变状态）。
func unsafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	default:
		return true
	}
}

// sameOrigin 判断写请求是否来自本站。
//
// 规则：
//   - 有 Origin：scheme 必须与当前请求一致，host 必须匹配（忽略默认端口大小写差异）；
//   - 没有 Origin 但有 Sec-Fetch-Site：只接受 same-origin / none；
//   - 两者都没有：视为非浏览器客户端，放行。
func sameOrigin(r *http.Request) bool {
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		u, err := url.Parse(origin)
		if err != nil || u.Host == "" {
			return false
		}
		wantScheme := "http"
		if isHTTPS(r) {
			wantScheme = "https"
		}
		if !strings.EqualFold(u.Scheme, wantScheme) {
			return false
		}
		return sameHost(u.Host, r.Host, wantScheme)
	}
	if site := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site")); site != "" {
		return site == "same-origin" || site == "none"
	}
	return true
}

// sameHost 比较 host[:port]；浏览器在 Origin 里会省略默认端口，
// 而反向代理传下来的 Host 可能带也可能不带，两种都要认。
func sameHost(originHost, requestHost, scheme string) bool {
	if strings.EqualFold(originHost, requestHost) {
		return true
	}
	defaultPort := ":80"
	if scheme == "https" {
		defaultPort = ":443"
	}
	return strings.EqualFold(strings.TrimSuffix(originHost, defaultPort), strings.TrimSuffix(requestHost, defaultPort))
}
