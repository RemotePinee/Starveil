package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// 支付回调地址的两个固定路径：后台只需填一个可公网访问的基地址，
// 路径由服务端决定，避免运营手抄路径抄错（`/api/v1.Payment/notify` 少一段就收不到钱）。
const (
	PaymentNotifyPath = "/api/v1.Payment/notify"
	PaymentReturnPath = "/api/v1.Payment/return"
	// PayNotifyBaseKey 是后台"支付回调基地址"的配置键（落在 setting 表）。
	PayNotifyBaseKey = "pay_notify_base"
)

// ErrBadPayNotifyBase 表示后台填的回调基地址不合法。
var ErrBadPayNotifyBase = errors.New("service: 回调基地址必须是 http(s) 的域名或站点根地址")

// NormalizeNotifyBase 把后台输入收敛成"协议 + 主机"。
//
// 允许直接粘完整回调地址（运营最常从支付平台后台复制那一整条），
// 这时把已知的 notify/return 路径剥掉，只留下基地址；
// 只接受 http/https，且不允许带 query/fragment——留个 ?x=1 会让签名对不上。
func NormalizeNotifyBase(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	for _, suffix := range []string{PaymentNotifyPath, PaymentReturnPath} {
		v = strings.TrimSuffix(v, suffix)
	}
	v = strings.TrimRight(v, "/")
	u, err := url.Parse(v)
	if err != nil || u.Host == "" {
		return "", ErrBadPayNotifyBase
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", ErrBadPayNotifyBase
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", ErrBadPayNotifyBase
	}
	if u.Path != "" && u.Path != "/" {
		return "", ErrBadPayNotifyBase
	}
	return u.Scheme + "://" + u.Host, nil
}

// PaymentNotifyURL 由基地址拼回调地址；基地址为空时返回空串。
func PaymentNotifyURL(base string) string {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	if b == "" {
		return ""
	}
	return b + PaymentNotifyPath
}

// PaymentReturnURL 由基地址拼支付完成后的跳回地址。
func PaymentReturnURL(base string) string {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	if b == "" {
		return ""
	}
	return b + PaymentReturnPath
}

// WithNotifyBase 返回把回调地址替换成后台设置值的配置副本；base 为空时原样返回。
//
// 后台能改的意义：换域名、从测试切到生产、临时换公网入口都只是运营动作，
// 不需要登服务器改 .env 再重启——那是把运行期配置当成发版。
func (c PaymentConfig) WithNotifyBase(base string) PaymentConfig {
	if strings.TrimSpace(base) == "" {
		return c
	}
	c.NotifyURL = PaymentNotifyURL(base)
	c.ReturnURL = PaymentReturnURL(base)
	return c
}

// PayNotifySetting 读取后台设置的回调基地址（已归一化）。
func (s *AdminCommerceService) PayNotifySetting(ctx context.Context) (string, error) {
	pairs, err := s.repo.AdminSettings(ctx)
	if err != nil {
		return "", err
	}
	base, err := NormalizeNotifyBase(pairs[PayNotifyBaseKey])
	if err != nil {
		// 库里存了脏值：当没配，回落到环境变量，而不是让下单直接失败
		return "", nil
	}
	return base, nil
}

// SavePayNotify 保存回调基地址；空串表示删掉这条设置（回落到环境变量）。
func (s *AdminCommerceService) SavePayNotify(ctx context.Context, raw string) (string, error) {
	base, err := NormalizeNotifyBase(raw)
	if err != nil {
		return "", err
	}
	if err := s.repo.AdminSaveSettings(ctx, map[string]string{PayNotifyBaseKey: base}); err != nil {
		return "", fmt.Errorf("service: 保存回调基地址失败: %w", err)
	}
	return base, nil
}
