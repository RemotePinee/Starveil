package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
)

// 短信与设备登录：客户端 v1.auth/registerSms、findpasssms、findpass、deviceLogin。

var phonePattern = regexp.MustCompile(`^1[3-9]\d{9}$`)

// ErrSmsNotConfigured 表示未配置短信通道。
var ErrSmsNotConfigured = errors.New("service: 未配置短信通道")

// ErrSmsTooOften 表示当天发送次数超限。
var ErrSmsTooOften = errors.New("service: 今日短信次数已达上限")

// ErrBadSmsCode 验证码错误或已过期。
var ErrBadSmsCode = errors.New("service: 验证码错误或已过期")

// SendSms 发送验证码：purpose 取 register / findpass。
//
// 频控按手机号计（setting.sms_daily_limit），验证码只存 SHA-256。
func (s *AccountService) SendSms(ctx context.Context, phone, purpose string, ip string) error {
	phone = strings.TrimSpace(phone)
	if !phonePattern.MatchString(phone) {
		return ErrWeakInput
	}
	limit := settingOr(ctx, s, "sms_daily_limit")
	if limit <= 0 {
		limit = 10
	}
	used, err := s.repo.CountSmsToday(ctx, phone, s.now())
	if err != nil {
		return fmt.Errorf("service: 统计短信次数失败: %w", err)
	}
	if used >= limit {
		return ErrSmsTooOften
	}

	ttl := settingOr(ctx, s, "sms_ttl_seconds")
	if ttl <= 0 {
		ttl = 300
	}
	code, err := s.repo.CreateSmsCode(ctx, phone, purpose, time.Duration(ttl)*time.Second, ip)
	if err != nil {
		return fmt.Errorf("service: 生成验证码失败: %w", err)
	}
	return s.deliverSms(ctx, phone, code)
}

// deliverSms 调短信网关；未配置时返回明确错误（不静默成功）。
func (s *AccountService) deliverSms(ctx context.Context, phone, code string) error {
	endpoint, err := s.repo.SettingString(ctx, "sms_http_url", "")
	if err != nil {
		return fmt.Errorf("service: 读取短信配置失败: %w", err)
	}
	if endpoint == "" {
		return ErrSmsNotConfigured
	}
	q := url.Values{}
	q.Set("phone", phone)
	q.Set("code", code)
	target := endpoint
	if strings.Contains(endpoint, "?") {
		target += "&" + q.Encode()
	} else {
		target += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return fmt.Errorf("service: 构造短信请求失败: %w", err)
	}
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("service: 发送短信失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 400 {
		return fmt.Errorf("service: 短信网关返回 %d", resp.StatusCode)
	}
	return nil
}

// DeviceLogin 设备登录：同一 token 复用账号，首次自动建号并下发 cookie。
func (s *AccountService) DeviceLogin(ctx context.Context, token string) (Session, error) {
	token = strings.TrimSpace(token)
	if len(token) < 16 || len(token) > 64 {
		return Session{}, ErrWeakInput
	}
	id, err := s.repo.FindOrCreateByDevice(ctx, token)
	if err != nil {
		return Session{}, fmt.Errorf("service: 设备登录失败: %w", err)
	}
	salt, name, err := s.repo.SessionSaltAndName(ctx, id)
	if err != nil {
		return Session{}, fmt.Errorf("service: 读取会话信息失败: %w", err)
	}
	profile, err := s.repo.Profile(ctx, id, s.now())
	if err != nil {
		return Session{}, fmt.Errorf("service: 读取账号资料失败: %w", err)
	}
	return Session{
		AccountID: id,
		Username:  name,
		UserCheck: account.UserCheck(salt, name, id),
		Profile:   profile,
	}, nil
}

// FindPass 用验证码重置口令并直接登录。
func (s *AccountService) FindPass(ctx context.Context, phone, code, newPassword string) (Session, error) {
	phone = strings.TrimSpace(phone)
	if !phonePattern.MatchString(phone) || len(newPassword) < minPasswordLen {
		return Session{}, ErrWeakInput
	}
	ok, err := s.repo.VerifySmsCode(ctx, phone, "findpass", code)
	if err != nil {
		return Session{}, fmt.Errorf("service: 校验验证码失败: %w", err)
	}
	if !ok {
		return Session{}, ErrBadSmsCode
	}
	hash, err := account.HashPassword(newPassword)
	if err != nil {
		return Session{}, fmt.Errorf("service: 生成口令哈希失败: %w", err)
	}
	if _, err := s.repo.ResetPassword(ctx, phone, hash); err != nil {
		return Session{}, fmt.Errorf("service: 重置口令失败: %w", err)
	}
	// 重置成功后直接用手机号找到账号并下发登录态
	cred, err := s.repo.CredentialsByPhone(ctx, phone)
	if err != nil {
		return Session{}, fmt.Errorf("service: 查找账号失败: %w", err)
	}
	return s.session(ctx, cred, s.now())
}
