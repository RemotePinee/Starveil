package collect

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
)

// 采集源的 SSRF 防护。
//
// 采集地址由后台运营手填（也能被撞库进来的账号改），`http.Client` 会原样去连：
// 填 `http://127.0.0.1:8080/` 就能借服务端读内网面板，填 `169.254.169.254`
// 就能拿到云主机元数据里的临时凭证。三道闸门：
//  1. 入参只允许 http/https（顺手挡掉 file:// / gopher:// 这类协议）；
//  2. 拨号时解析域名、逐个校验解析结果，再连已校验的那个 IP
//     —— 域名可以解析到 127.0.0.1（DNS rebinding），只在入参校验字面量没用；
//  3. 重定向逐跳复核并限次，否则一个 302 就能把请求带到内网。

// blockedPrefixes 返回需要拦下的额外地址段。
//
// loopback / RFC1918 / 链路本地 / ULA 由 netip 自带判断覆盖，
// 这里补的是容易被忽略的几段：CGNAT（云厂商内网常用）、0.0.0.0/8、
// 以及 IPv4 广播地址。表构造一次后只读，不必每次拨号重新解析。
func blockedPrefixes() []netip.Prefix {
	prefixesOnce.Do(func() {
		prefixes = []netip.Prefix{
			netip.MustParsePrefix("0.0.0.0/8"),
			netip.MustParsePrefix("100.64.0.0/10"),
			netip.MustParsePrefix("192.0.0.0/24"),
			netip.MustParsePrefix("198.18.0.0/15"),
			netip.MustParsePrefix("255.255.255.255/32"),
		}
	})
	return prefixes
}

//nolint:gochecknoglobals // 只读网段表：进程内构造一次，之后只读，不承载跨请求状态
var (
	prefixesOnce sync.Once
	prefixes     []netip.Prefix
)

// maxRedirects 是允许的跳转次数：采集源正常最多一跳（http→https）。
const maxRedirects = 3

// ValidateSourceURL 校验采集地址：协议白名单 + 主机不能是内网字面量。
//
// 域名这里解析不了（DNS 随时可变），真正的拦截在 safeDialContext。
func ValidateSourceURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("collect: 采集源地址无法解析: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("collect: 采集源只支持 http/https，收到 %q", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("collect: 采集源缺少主机名")
	}
	if addr, err := netip.ParseAddr(host); err == nil && blockedAddr(addr) {
		return fmt.Errorf("collect: 采集源指向内网地址 %s", host)
	}
	return nil
}

// blockedAddr 判断地址是否禁止访问（内网、回环、链路本地等）。
func blockedAddr(addr netip.Addr) bool {
	addr = addr.Unmap()
	if !addr.IsValid() || addr.IsLoopback() || addr.IsPrivate() ||
		addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() ||
		addr.IsMulticast() || addr.IsUnspecified() {
		return true
	}
	for _, prefix := range blockedPrefixes() {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// safeTransport 构造受控 Transport。
//
// Proxy 显式置空：http.ProxyFromEnvironment 会把请求交给环境里的代理，
// 等于让代理替我们连内网，绕开下面所有 IP 校验。
func safeTransport() *http.Transport {
	dialer := &net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy:                 nil,
		DialContext:           safeDialContext(dialer),
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 20 * time.Second,
		MaxIdleConns:          8,
		IdleConnTimeout:       60 * time.Second,
	}
}

// safeDialContext 先解析、再校验、最后连已校验的 IP。
//
// 关键点：校验与连接用同一个 IP。若先校验域名再交给 dialer 重新解析，
// 中间人可以在两次解析之间把记录换掉（DNS rebinding），校验就白做了。
func safeDialContext(dialer *net.Dialer) func(ctx context.Context, network, addr string) (net.Conn, error) {
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("collect: 解析目标地址失败: %w", err)
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("collect: 解析采集源域名失败: %w", err)
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("collect: 采集源域名没有可用地址")
		}
		for _, ip := range ips {
			parsed, ok := netip.AddrFromSlice(ip.IP)
			if !ok || blockedAddr(parsed) {
				return nil, fmt.Errorf("collect: 采集源解析到受限地址 %s，已拦截", ip.IP)
			}
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
	}
}

// redirectGuard 限制跳转次数，并在每一跳重新校验目标。
//
// 只校验首个 URL 是不够的：采集源回一个 302 到 http://127.0.0.1/ 就绕过了入参校验。
func redirectGuard(max int) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if len(via) >= max {
			return fmt.Errorf("collect: 重定向次数超过 %d，已停止", max)
		}
		return ValidateSourceURL(req.URL.String())
	}
}

// NewSafeHTTPClient 构造带三道 SSRF 防护的 HTTP 客户端（禁代理、拨号校验 IP、限跳数）。
//
// 不设全局 Client.Timeout，由调用方传入的 request context 控制总耗时，
// 让流式下载较大安装包时不会被固定短超时误伤；requireHTTPS 为 true 时
// 在跳转后继续强制校验目标必须保持 https 协议。
func NewSafeHTTPClient(requireHTTPS bool) *http.Client {
	return &http.Client{
		Transport: safeTransport(),
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if err := redirectGuard(maxRedirects)(req, via); err != nil {
				return err
			}
			if requireHTTPS && req.URL.Scheme != "https" {
				return fmt.Errorf("redirect: 仅允许跳转到 https 地址，收到 %q", req.URL.Scheme)
			}
			return nil
		},
	}
}
