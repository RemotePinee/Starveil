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
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 短信与设备登录：客户端 v1.auth/registerSms、findpasssms、findpass、deviceLogin。

var phonePattern = regexp.MustCompile(`^1[3-9]\d{9}$`)

// 短信相关业务错误。
var (
	// ErrSmsNotConfigured 表示未配置短信通道。
	ErrSmsNotConfigured = errors.New("service: 未配置短信通道")
	// ErrSmsTooOften 表示发送次数超限（单号日限额 / 单 IP 小时限额 / 全站日配额）。
	ErrSmsTooOften = errors.New("service: 短信发送次数已达上限")
	// ErrBadSmsCode 验证码错误或已过期。
	ErrBadSmsCode = errors.New("service: 验证码错误或已过期")
	// ErrSmsBlocked 手机号因验证码爆破被临时拉黑。
	ErrSmsBlocked = errors.New("service: 该手机号验证码错误次数过多，请稍后再试")
)

// smsSpreadWindow 是"同一号码被多个 IP 索取验证码"的观察窗口。
const smsSpreadWindow = 30 * time.Minute

// SendSms 发送验证码：purpose 取 register / findpass。
//
// 三道限额一起看：单号日限额（setting.sms_daily_limit，老行为）、
// 单 IP 小时限额、全站日配额。只按号码计次时，攻击者换号就能一直发——
// 既烧短信费，又让被填的号码收到骚扰短信。
func (s *AccountService) SendSms(ctx context.Context, phone, purpose, ip string) error {
	phone = strings.TrimSpace(phone)
	if !phonePattern.MatchString(phone) {
		return ErrWeakInput
	}
	blocked, err := s.repo.SmsBlocked(ctx, phone)
	if err != nil {
		return fmt.Errorf("service: 查询短信拉黑状态失败: %w", err)
	}
	if blocked {
		// 拉黑期内连"重发"也拒：重发是爆破的下一个入口，不是独立能力。
		return ErrSmsBlocked
	}
	if err := s.reserveSmsQuota(ctx, phone, ip); err != nil {
		return err
	}
	ttl := settingOr(ctx, s, "sms_ttl_seconds")
	if ttl <= 0 {
		ttl = 300
	}
	code, err := s.repo.CreateSmsCode(ctx, phone, purpose, time.Duration(ttl)*time.Second, ip)
	if err != nil {
		return fmt.Errorf("service: 生成验证码失败: %w", err)
	}
	s.alertSmsIPSpread(ctx, phone)
	return s.deliverSms(ctx, phone, code)
}

// reserveSmsQuota 检查并占用一次发送额度。
func (s *AccountService) reserveSmsQuota(ctx context.Context, phone, ip string) error {
	daily := settingOr(ctx, s, "sms_daily_limit")
	if daily <= 0 {
		daily = 10
	}
	used, err := s.repo.CountSmsToday(ctx, phone, s.now())
	if err != nil {
		return fmt.Errorf("service: 统计短信次数失败: %w", err)
	}
	if used >= daily {
		return ErrSmsTooOften
	}
	global := settingOr(ctx, s, "sms_global_daily_limit")
	if global <= 0 {
		global = smsGlobalDailyLimit
	}
	rules := smsSendRules(ip, global)
	if err := s.checkThrottle(ctx, rules); err != nil {
		return err
	}
	s.guard.Count(ctx, rules...)
	return nil
}

// alertSmsIPSpread 同一号码短时间内被多个 IP 索取验证码时告警。
//
// 只记日志不拦截：号码主人换网络是正常现象，硬拦会误伤真实用户；
// 这个信号的价值是让运营看见"有人在用我们的短信通道刷别家的号码"。
func (s *AccountService) alertSmsIPSpread(ctx context.Context, phone string) {
	n, err := s.repo.DistinctSmsIPs(ctx, phone, s.now().Add(-smsSpreadWindow))
	if err != nil {
		applog.From(ctx).Warn("统计短信来源 IP 失败", "err", err.Error())
		return
	}
	if n < 2 {
		return
	}
	applog.From(ctx).Warn("同一手机号被多个 IP 索取验证码，疑似换号轰炸",
		"phone", maskPhone(phone), "distinct_ip", n)
}

// maskPhone 日志里只留前三位与后四位：日志本身不能变成号码库。
func maskPhone(phone string) string {
	if len(phone) < 8 {
		return "***"
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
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
//
// 三件事必须一起做，缺一条都留口子：
//  1. 验证码按失败次数守卫（超限作废 + 拉黑号码），否则 6 位码可以被穷举；
//  2. 按 IP 限流，挡住"换个号码接着撞"；
//  3. 改密时轮换会话盐，把拿着被盗 cookie 的会话一起踢下线。
func (s *AccountService) FindPass(
	ctx context.Context, phone, code, newPassword, ip string,
) (Session, error) {
	phone = strings.TrimSpace(phone)
	if !phonePattern.MatchString(phone) || len(newPassword) < minPasswordLen {
		return Session{}, ErrWeakInput
	}
	rules := findPassRules(ip)
	if err := s.checkThrottle(ctx, rules); err != nil {
		return Session{}, err
	}
	ok, err := s.repo.VerifySmsCodeGuarded(ctx, phone, "findpass", code)
	if errors.Is(err, mysql.ErrSmsBlocked) {
		return Session{}, ErrSmsBlocked
	}
	if err != nil {
		return Session{}, fmt.Errorf("service: 校验验证码失败: %w", err)
	}
	if !ok {
		s.guard.Fail(ctx, rules...)
		return Session{}, ErrBadSmsCode
	}
	s.guard.Reset(ctx, rules...)
	return s.resetAndLogin(ctx, phone, newPassword)
}

// resetAndLogin 改密 + 轮换会话盐 + 下发登录态。
func (s *AccountService) resetAndLogin(ctx context.Context, phone, newPassword string) (Session, error) {
	hash, err := account.HashPassword(newPassword)
	if err != nil {
		return Session{}, fmt.Errorf("service: 生成口令哈希失败: %w", err)
	}
	if _, err := s.repo.ResetPasswordRotatingSalt(ctx, phone, hash); err != nil {
		return Session{}, fmt.Errorf("service: 重置口令失败: %w", err)
	}
	// 重置成功后直接用手机号找到账号并下发登录态（盐已换，user_check 按新盐算）
	cred, err := s.repo.CredentialsByPhone(ctx, phone)
	if err != nil {
		return Session{}, fmt.Errorf("service: 查找账号失败: %w", err)
	}
	return s.session(ctx, cred, s.now())
}
