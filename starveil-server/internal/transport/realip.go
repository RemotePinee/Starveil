package transport

import (
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// 真实客户端 IP 的还原。
//
// 生产部署几乎一定在反向代理后面（nginx → 本服务），此时 RemoteAddr 是反代的
// 内网地址：后台登录频控按它计数，等于全站管理员共用一个键——一个脚本试错
// 5 次就把整个后台锁 15 分钟，锁的是运营而不是攻击者。
//
// 但无条件采信 X-Forwarded-For 更糟：客户端自己就能填一个随机值，
// 每次换个 "IP" 就绕过所有频控。所以只有"直连对端在可信代理白名单里"
// 时才采信转发头，白名单来自 TRUSTED_PROXIES（CIDR 列表）。

// ParseTrustedProxies 解析 TRUSTED_PROXIES：逗号分隔的 CIDR 或单个 IP。
//
// 返回空切片表示"不信任任何代理"——这是不配环境变量时的默认行为，
// 宁可把用户都记成反代 IP，也不要把伪造 IP 放进频控与审计。
func ParseTrustedProxies(raw string) ([]netip.Prefix, error) {
	out := make([]netip.Prefix, 0, 4)
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if prefix, err := netip.ParsePrefix(item); err == nil {
			out = append(out, prefix.Masked())
			continue
		}
		addr, err := netip.ParseAddr(item)
		if err != nil {
			return nil, fmt.Errorf("transport: 非法可信代理 %q: %w", item, err)
		}
		out = append(out, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return out, nil
}

// RealIP 在直连对端可信时，用转发头推出真实客户端 IP，并改写 RemoteAddr。
//
// 改写 RemoteAddr 而不是另起一套取值函数：下游（频控、审计、访问日志）
// 用的仍是同一个 clientIP，只有一份实现，不会出现"日志里是 A、审计里是 B"。
func RealIP(trusted []netip.Prefix) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if len(trusted) == 0 {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if ip, ok := realIPFrom(r, trusted); ok {
				r.RemoteAddr = net.JoinHostPort(ip, "0")
			}
			next.ServeHTTP(w, r)
		})
	}
}

// realIPFrom 取真实客户端地址；对端不可信时返回 false。
func realIPFrom(r *http.Request, trusted []netip.Prefix) (string, bool) {
	peer, err := netip.ParseAddr(hostOnly(r.RemoteAddr))
	if err != nil || !trustedContains(trusted, peer) {
		return "", false
	}
	// XFF 从右往左看：最左一段是客户端自己写的，右边才是代理逐跳追加的，
	// 取最左等于让攻击者自选 IP。
	hops := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		addr, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			// 链路里有非法值：整条不采信，退回直连地址（宁可少信息，不要假信息）
			break
		}
		if !trustedContains(trusted, addr) {
			return addr.String(), true
		}
	}
	if addr, err := netip.ParseAddr(strings.TrimSpace(r.Header.Get("X-Real-IP"))); err == nil {
		return addr.String(), true
	}
	return "", false
}

// hostOnly 去掉 host:port 里的端口。
func hostOnly(remoteAddr string) string {
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return host
	}
	return remoteAddr
}

// ClientIP 返回请求的对端地址（已去掉端口）。
//
// RealIP 中间件在可信代理场景下会先把 RemoteAddr 改写成真实客户端，
// 所以这里是全服务唯一的取值点；handlers 里的 clientIP 只是薄封装。
func ClientIP(r *http.Request) string { return hostOnly(r.RemoteAddr) }

// trustedContains 判断地址是否落在白名单内（IPv4 映射地址先归一）。
func trustedContains(list []netip.Prefix, addr netip.Addr) bool {
	addr = addr.Unmap()
	for _, prefix := range list {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}
