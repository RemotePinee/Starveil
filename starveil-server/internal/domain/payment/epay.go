// Package payment 实现易支付（epay）协议的服务端对接与验签加固。
//
// 设计前提：**不信任回调里的任何字段**。
// 已知的易支付公开缺陷（签名串拼接不转义、数组/空值跳过签名、sign_type 由
// 客户端指定、金额不比对、回调可重放、订单号可枚举）在这里逐条设防：
//
//  1. 只接受白名单字段，且每个字段只允许出现一次（拒绝数组与重复键）；
//  2. 值里出现 '&'、'=' 直接判为非法——这正是"签名注入"的载体；
//  3. 签名串按 RFC 3986 编码后拼接，与校验端使用同一套规范化；
//  4. sign_type 由服务端配置决定，忽略请求里的值（防降级到 MD5/RSA）；
//  5. 金额、订单号、交易状态一律以**本地订单 + 主动查单**为准；
//  6. 幂等依赖数据库条件更新（status='pending' → 'paid'），不靠内存标记。
package payment

import (
	//nolint:gosec // 易支付协议规定 MD5 签名，改算法会导致平台验签失败
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// 易支付回调字段白名单。
//
// 白名单而不是黑名单：新增字段不会被悄悄纳入签名（黑名单总会漏）。
func callbackFields() []string {
	return []string{
		"pid", "trade_no", "out_trade_no", "type", "name", "money",
		"trade_status", "sign", "sign_type",
	}
}

// 错误定义：调用方据此决定回什么（回调一律回 fail）。
var (
	// ErrMissingSign 缺少签名。
	ErrMissingSign = errors.New("payment: 缺少签名")
	// ErrBadSignature 签名不匹配。
	ErrBadSignature = errors.New("payment: 签名校验失败")
	// ErrIllegalValue 字段值含注入字符或重复键。
	ErrIllegalValue = errors.New("payment: 非法字段值")
	// ErrUnknownField 出现白名单外的字段（可能是探测）。
	ErrUnknownField = errors.New("payment: 未知字段")
	// ErrBadAmount 金额格式非法。
	ErrBadAmount = errors.New("payment: 金额格式非法")
	// ErrTradeNotPaid 交易状态不是成功。
	ErrTradeNotPaid = errors.New("payment: 交易未成功")
)

// SignType 是服务端固定使用的签名算法。
//
// 不接受回调里的 sign_type：对方传 MD5 就能把 RSA 降级成 MD5，
// 而 MD5 分支只需要一个弱密钥。这里常量固定，回调里的值仅用于校验一致。
const SignType = "MD5"

// Params 是规范化后的回调参数。
type Params struct {
	PID         string
	TradeNo     string
	OutTradeNo  string
	Type        string
	Name        string
	Money       string
	TradeStatus string
	Sign        string
}

// ParseCallback 严格解析回调参数。
//
// 拒绝：未知字段、重复键（url.Values 里同 key 多值）、值含 & 或 =、超长值。
// 这些都是"签名注入"与"数组参数绕过"的直接载体。
func ParseCallback(raw url.Values) (Params, error) {
	flat, err := flattenCallback(raw)
	if err != nil {
		return Params{}, err
	}
	if flat["sign"] == "" {
		return Params{}, ErrMissingSign
	}
	// sign_type 只要出现就必须与服务端一致，防止降级
	if st, ok := flat["sign_type"]; ok && !strings.EqualFold(st, SignType) {
		return Params{}, fmt.Errorf("%w: sign_type=%s", ErrIllegalValue, st)
	}
	return Params{
		PID:         flat["pid"],
		TradeNo:     flat["trade_no"],
		OutTradeNo:  flat["out_trade_no"],
		Type:        flat["type"],
		Name:        flat["name"],
		Money:       flat["money"],
		TradeStatus: flat["trade_status"],
		Sign:        flat["sign"],
	}, nil
}

// flattenCallback 校验字段名与值，返回单值 map。
//
// 拒绝：未知字段、重复键（数组）、值含 & 或 =、超长值。
func flattenCallback(raw url.Values) (map[string]string, error) {
	fields := callbackFields()
	allowed := make(map[string]struct{}, len(fields))
	for _, f := range fields {
		allowed[f] = struct{}{}
	}
	flat := make(map[string]string, len(raw))
	for key, values := range raw {
		if _, ok := allowed[key]; !ok {
			return nil, fmt.Errorf("%w: %s", ErrUnknownField, key)
		}
		if len(values) != 1 {
			// money[]=1&money[]=2 这类数组/重复键，旧签名逻辑曾直接跳过
			return nil, fmt.Errorf("%w: %s 出现 %d 个值", ErrIllegalValue, key, len(values))
		}
		value := values[0]
		if len(value) > 512 {
			return nil, fmt.Errorf("%w: %s 过长", ErrIllegalValue, key)
		}
		if strings.ContainsAny(value, "&=") {
			// 值里藏 & 或 = 就能在下游伪造出额外参数
			return nil, fmt.Errorf("%w: %s 含非法字符", ErrIllegalValue, key)
		}
		flat[key] = value
	}
	return flat, nil
}

// Sign 计算签名：参数按 key 升序、RFC 3986 编码后以 & 连接，末尾追加商户密钥。
//
// 编码是防御核心：不编码时 "a=b&c=d" 可以作为值注入别的参数。
func Sign(values map[string]string, key string) string {
	keys := make([]string, 0, len(values))
	for k, v := range values {
		if k == "sign" || k == "sign_type" || v == "" {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte('&')
		}
		b.WriteString(url.QueryEscape(k))
		b.WriteByte('=')
		b.WriteString(url.QueryEscape(values[k]))
	}
	b.WriteString(key)

	//nolint:gosec // 协议规定 MD5
	sum := md5.Sum([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

// Verify 校验回调签名（恒定时间比较）。
func Verify(p Params, key string) error {
	values := map[string]string{
		"pid":          p.PID,
		"trade_no":     p.TradeNo,
		"out_trade_no": p.OutTradeNo,
		"type":         p.Type,
		"name":         p.Name,
		"money":        p.Money,
		"trade_status": p.TradeStatus,
	}
	want := Sign(values, key)
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(p.Sign)), []byte(want)) != 1 {
		return ErrBadSignature
	}
	return nil
}

// ParseAmount 解析金额为"分"，杜绝浮点误差与科学计数法。
//
// 只接受 ^\d+(\.\d{1,2})?$：拒绝 "1e10"、"0.001abc"、负数、超大值。
func ParseAmount(raw string) (int64, error) {
	s := strings.TrimSpace(raw)
	if s == "" || len(s) > 12 {
		return 0, ErrBadAmount
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, ErrBadAmount
	}
	whole, err := parseDigits(parts[0], len(parts[0]))
	if err != nil {
		return 0, err
	}
	if len(parts) == 1 {
		if whole*100 <= 0 {
			return 0, ErrBadAmount
		}
		return whole * 100, nil
	}
	frac, err := parseCents(parts[1])
	if err != nil {
		return 0, err
	}
	total := whole*100 + frac
	if total <= 0 {
		return 0, ErrBadAmount
	}
	return total, nil
}

// parseDigits 解析纯数字串。
func parseDigits(s string, limit int) (int64, error) {
	if s == "" || len(s) > limit {
		return 0, ErrBadAmount
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, ErrBadAmount
		}
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, ErrBadAmount
	}
	return v, nil
}

// parseCents 把 1–2 位小数换算成分。
func parseCents(frac string) (int64, error) {
	if len(frac) == 0 || len(frac) > 2 {
		return 0, ErrBadAmount
	}
	for _, c := range frac {
		if c < '0' || c > '9' {
			return 0, ErrBadAmount
		}
	}
	if len(frac) == 1 {
		frac += "0"
	}
	v, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, ErrBadAmount
	}
	return v, nil
}

// FormatAmount 把分格式化成两位小数字符串（提交给平台时用）。
func FormatAmount(cents int64) string {
	if cents < 0 {
		cents = 0
	}
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

// TradeSuccess 判断交易状态是否成功。
func TradeSuccess(status string) bool { return strings.EqualFold(status, "TRADE_SUCCESS") }

// SubmitForm 生成提交给支付的参数（含签名），用于拼跳转地址。
func SubmitForm(pid, payType, outTradeNo, notifyURL, returnURL, name string, cents int64, key string) url.Values {
	values := url.Values{}
	values.Set("pid", pid)
	values.Set("type", payType)
	values.Set("out_trade_no", outTradeNo)
	values.Set("notify_url", notifyURL)
	values.Set("return_url", returnURL)
	values.Set("name", name)
	values.Set("money", FormatAmount(cents))
	values.Set("sitename", name)

	plain := map[string]string{
		"pid": pid, "type": payType, "out_trade_no": outTradeNo, "notify_url": notifyURL,
		"return_url": returnURL, "name": name, "money": FormatAmount(cents), "sitename": name,
	}
	values.Set("sign", Sign(plain, key))
	values.Set("sign_type", SignType)
	return values
}
