package handlers

import (
	"net/http"
	"strings"
)

// requestBaseURL 由当前请求推导"部署在哪"：协议 + 主机。
//
// 为什么不在配置里写死：回调路径是固定的，变的是域名/IP，而它本来就能从
// 这次请求里读出来（反代用 X-Forwarded-Proto / X-Forwarded-Host 还原真实入口）。
// 默认值走这里是"配错了也能跑"的兜底——运营换域名、换公网 IP 不需要动服务器。
// 后台仍保留手动覆盖：反代没传头、或者想固定到另一个域名时用它纠正。
func requestBaseURL(r *http.Request) string {
	if r == nil {
		return ""
	}
	host := strings.TrimSpace(r.Host)
	if fwd := r.Header.Get("X-Forwarded-Host"); fwd != "" {
		host = strings.TrimSpace(strings.Split(fwd, ",")[0])
	}
	if host == "" {
		return ""
	}
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + host
}
