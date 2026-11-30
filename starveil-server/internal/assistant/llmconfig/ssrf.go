package llmconfig

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrSSRF 表示模型地址不是公网 HTTPS；文案不回显解析出的内网 IP。
var ErrSSRF = errors.New("assistant: 模型地址必须是公网 HTTPS")

// lookupIPs 可注入，单测用它模拟 DNS 解析。
type lookupIPs func(ctx context.Context, host string) ([]net.IP, error)

func defaultLookup(ctx context.Context, host string) ([]net.IP, error) {
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	out := make([]net.IP, 0, len(addrs))
	for _, a := range addrs {
		out = append(out, a.IP)
	}
	return out, nil
}

// ValidateBaseURL 校验 https + 解析结果全部是公网地址。
func ValidateBaseURL(ctx context.Context, raw string, allowHosts []string, lookup lookupIPs) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ErrSSRF
	}
	host := u.Hostname()
	if len(allowHosts) > 0 && !hostAllowed(host, allowHosts) {
		return ErrSSRF
	}
	if lookup == nil {
		lookup = defaultLookup
	}
	var ips []net.IP
	if lit := net.ParseIP(host); lit != nil {
		ips = []net.IP{lit}
	} else {
		var err error
		ips, err = lookup(ctx, host)
		if err != nil || len(ips) == 0 {
			return fmt.Errorf("%w: 域名无法解析", ErrSSRF)
		}
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return ErrSSRF
		}
	}
	return nil
}

func hostAllowed(host string, allow []string) bool {
	for _, h := range allow {
		if strings.EqualFold(strings.TrimSpace(h), host) {
			return true
		}
	}
	return false
}

// publicIP 拒绝 loopback/私网/链路本地/未指定/组播；Go 的 IsPrivate 已覆盖
// 10/8、172.16/12、192.168/16 与 fc00::/7，IsLinkLocalUnicast 覆盖 169.254/16。
func publicIP(ip net.IP) bool {
	if ip == nil || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	return true
}

// safeTransport 在 Dial 时重新解析并校验，防 DNS rebinding；代理关闭。
func safeTransport(allowHosts []string, lookup lookupIPs) *http.Transport {
	if lookup == nil {
		lookup = defaultLookup
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	return &http.Transport{
		Proxy:                 nil,
		ForceAttemptHTTP2:     true,
		ResponseHeaderTimeout: 2 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, ErrSSRF
			}
			if len(allowHosts) > 0 && !hostAllowed(host, allowHosts) {
				return nil, ErrSSRF
			}
			var ips []net.IP
			if lit := net.ParseIP(host); lit != nil {
				ips = []net.IP{lit}
			} else {
				var err error
				ips, err = lookup(ctx, host)
				if err != nil || len(ips) == 0 {
					return nil, ErrSSRF
				}
			}
			for _, ip := range ips {
				if !publicIP(ip) {
					return nil, ErrSSRF
				}
			}
			// 用解析出的 IP 建连，TLS SNI 仍是原 host。
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].String(), port))
		},
	}
}
