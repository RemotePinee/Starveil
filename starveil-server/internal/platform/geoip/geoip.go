// Package geoip 把 IP 解析成省级地区短名，供后台「用户地区分布」统计。
//
// 数据源是 ip2region 的 xdb 文件（由 scripts/fetch-geoip.sh 拉取，不入库）。
// 解析结果写进 account.region：多数是省级短名（广东 / 北京 / 内蒙古），
// 另外三种扩展值是「境外」「内网」「未知」。这些字符串会出现在 GROUP BY
// 结果与后台页面上，改文案等于让历史数据和新数据分成两组，别顺手美化。
//
// 空串不在这里，它的语义是「没解析过」（地区库缺失时写入），
// 与「解析出来就是未知」必须能区分，否则回填脚本无从判断要不要重算。
package geoip

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"

	"github.com/lionsoul2014/ip2region/binding/golang/xdb"
)

// 三类非省份结果。
const (
	// Unknown 表示 IP 有效，但 xdb 给不出中国境内的省份（含查询失败）。
	Unknown = "未知"
	// Overseas 表示 IP 落在境外。
	Overseas = "境外"
	// Intranet 表示内网 / 回环 / 链路本地地址（127.0.0.1、192.168.1.1、::1）。
	Intranet = "内网"
)

// countryChina 是 xdb 记录里的中国标识。
const countryChina = "中国"

// ErrDisabled 表示解析器未启用（没配 xdb，或 Open 失败后调用方降级成了 nil）。
var ErrDisabled = errors.New("geoip: 解析器未启用")

// Resolver 是地区解析器。零值不可用，用 Open 构造。
//
// 内部只持有一个 xdb.Searcher，而它读文件时会 Seek，**不是并发安全的**，
// 所以这里用互斥锁把 Search 串起来。解析只在注册/登录各发生一次，
// 锁竞争可以忽略；换成 20 个 searcher 的连接池要给每个都开一个文件句柄，
// 收益抵不上复杂度。
type Resolver struct {
	mu       sync.Mutex
	searcher *xdb.Searcher
}

// Open 打开 xdb 文件。
//
// 用 NewWithFileOnly（带 vector index 的寻址）而不是全量加载：11MB 的库
// 读进内存就是常驻 11MB，而注册/登录的 QPS 远达不到需要内存寻址的量级。
// 文件缺失或格式不认识时返回错误，调用方应当降级为 nil Resolver。
func Open(path string) (*Resolver, error) {
	file := strings.TrimSpace(path)
	if file == "" {
		return nil, fmt.Errorf("geoip: xdb 路径为空")
	}
	header, err := xdb.LoadHeaderFromFile(file)
	if err != nil {
		return nil, fmt.Errorf("geoip: 读取 xdb 头失败: %w", err)
	}
	version, err := xdb.VersionFromHeader(header)
	if err != nil {
		return nil, fmt.Errorf("geoip: xdb 版本不支持: %w", err)
	}
	searcher, err := xdb.NewWithFileOnly(version, file)
	if err != nil {
		return nil, fmt.Errorf("geoip: 打开 xdb 失败: %w", err)
	}
	return &Resolver{searcher: searcher}, nil
}

// Close 释放 xdb 文件句柄；Resolver 为 nil 时安全。
func (r *Resolver) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.searcher != nil {
		r.searcher.Close()
		r.searcher = nil
	}
	return nil
}

// Province 返回 IP 所属的省级短名：广东 / 北京 / 内蒙古 …，或境外 / 内网 / 未知。
//
// 空 IP、非法 IP、Resolver 为 nil、查询失败统一返回 Unknown：统计口径上
// 「算不出地区」就是未知，调用方不必为每种情况写分支。
func (r *Resolver) Province(ip string) string {
	raw := strings.TrimSpace(ip)
	addr := net.ParseIP(raw)
	if addr == nil {
		return Unknown
	}
	if isIntranet(addr) {
		return Intranet
	}
	region, err := r.lookup(raw)
	if err != nil {
		return Unknown
	}
	return parseRegion(region)
}

// lookup 查 xdb；Resolver 为 nil 或已 Close 时返回 ErrDisabled，不 panic。
func (r *Resolver) lookup(ip string) (string, error) {
	if r == nil {
		return "", ErrDisabled
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.searcher == nil {
		return "", ErrDisabled
	}
	region, err := r.searcher.Search(ip)
	if err != nil {
		return "", fmt.Errorf("geoip: 查询失败: %w", err)
	}
	return region, nil
}

// isIntranet 判定内网与回环地址。自己判定、不指望 xdb：内网段在库里的记录是
// "0|0|0|内网IP|内网IP"（国家段不是「中国」），直接查只会落进「未知」，
// 而运营看到「未知」会以为解析坏了。
func isIntranet(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsUnspecified() || ip.IsMulticast()
}

// parseRegion 把 xdb 的原始记录解析成省份短名。
//
// 原始记录形如 `中国|0|广东省|深圳市|电信`（国家|区域|省份|城市|ISP）。
// 规则：非中国一律境外；中国取第 3 段，为空或 "0" 时退回第 2 段；都没有就是未知。
// 单独成函数是为了能脱离 xdb 文件测边界（见 geoip_test.go）。
func parseRegion(region string) string {
	fields := strings.Split(strings.TrimSpace(region), "|")
	country := strings.TrimSpace(fields[0])
	if country == "" || country == "0" {
		return Unknown
	}
	if country != countryChina {
		return Overseas
	}
	if name := shortProvince(fieldAt(fields, 2)); name != "" {
		return name
	}
	if name := shortProvince(fieldAt(fields, 1)); name != "" {
		return name
	}
	return Unknown
}

// fieldAt 取第 i 段并去掉两端空白；越界返回空串。
func fieldAt(fields []string, i int) string {
	if i < 0 || i >= len(fields) {
		return ""
	}
	return strings.TrimSpace(fields[i])
}

// shortProvince 把 xdb 的省级全名压成统计用的短名：广东省→广东、北京市→北京、
// 广西壮族自治区→广西。空、"0"、纯空白返回空串（调用方据此判断「没有这一段」）。
func shortProvince(name string) string {
	s := strings.TrimSpace(name)
	if s == "" || s == "0" {
		return ""
	}
	if short, ok := specialProvince(s); ok {
		return short
	}
	// 后缀从长到短：先剥「特别行政区」，否则「香港特别行政区」会被「市」以外的规则漏掉。
	for _, suffix := range []string{"特别行政区", "自治区", "省", "市"} {
		if trimmed := strings.TrimSuffix(s, suffix); trimmed != "" && trimmed != s {
			return trimmed
		}
	}
	return s
}

// specialProvince 处理必须整词替换的自治区与特别行政区：
// 通用后缀只能剥到「广西壮族」，那样的名字进了 GROUP BY 会和「广西」分成两行。
func specialProvince(name string) (string, bool) {
	switch name {
	case "内蒙古自治区":
		return "内蒙古", true
	case "广西壮族自治区":
		return "广西", true
	case "西藏自治区":
		return "西藏", true
	case "宁夏回族自治区":
		return "宁夏", true
	case "新疆维吾尔自治区":
		return "新疆", true
	case "香港特别行政区":
		return "香港", true
	case "澳门特别行政区":
		return "澳门", true
	default:
		return "", false
	}
}
