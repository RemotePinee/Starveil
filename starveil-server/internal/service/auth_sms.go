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
	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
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

// 设备登录的两道闸。
//
// 这个接口没有口令也没有验证码，客户端只要带一个 16–64 位的 token 就能拿到登录态，
// 而 token 由客户端自己生成，服务端无从判断它是不是"真设备"。旧实现于是变成了
// 一个公开的建号接口：脚本每次换一个随机 token，就落一个账号，
// 运营侧「新增用户」全是垃圾，还把账号表撑起来。
//
//  1. 单 IP 10 秒一次：脚本连发是主要形态，先把它压到接近人手的速度；
//  2. 单 IP 每小时最多建 deviceSignupLimit 个新号：老设备（token 已绑定）不计数，
//     正常用户换机、重装、卸载重登都碰不到这条线。
const (
	// deviceLoginWindow 是单 IP 的登录间隔。
	deviceLoginWindow = 10 * time.Second

	// deviceSignupWindow 与 deviceSignupLimit 是建号上限的窗口与阈值。
	//
	// 取 10 的理由：一个真实用户一小时内换设备加重装，最多建 2–3 个号，留三倍余量；
	// 而同一出口 IP 后面（校园网、公司 NAT、运营商 CGNAT）同时来十几个新人也要放行。
	// 再往上放宽就等于没限——脚本一小时刷几百个号照样过，这条上限也就白加了。
	deviceSignupWindow = time.Hour
	deviceSignupLimit  = 10
)

// scopeDeviceLogin 是设备登录的频控场景。
//
// 与 throttle.go 里那组 cooldown_* 分开：那组是"内容冷却"（同一账号 10 秒一条，
// 文案走「发送/下单太频繁」）；这里是登录尝试的配额，和 LoginRules 共用同一把
// limiter（AccountService.guard），被拦时回的是「请求过于频繁」，handler 映射 429。
const scopeDeviceLogin ratelimit.Scope = "device_login"

// ErrDeviceLoginLimited 表示这个 IP 建号太快，本次登录被拒。
//
// 单独一类错误，且**不打 error 级日志**：这是限速命中，不是故障。批量脚本会立刻
// 重试，每个被拒的请求记一行日志就等于把日志盘写满，还把真正的故障埋掉。
// 文案也不说"这个 IP 建了几个号"——那等于告诉脚本该把节奏调到多少。
var ErrDeviceLoginLimited = errors.New("service: 设备登录过于频繁，请稍后再试")

// DeviceRegistrar 是仓库可选实现的「带来源 IP 的设备建号」能力。
//
// 不写进 AccountRepo：单测里的 fake 大量用「嵌入 AccountRepo 接口 + 只实现用到的方法」
// 的写法，主接口每长一个方法，这些 fake 都得补一个与它无关的实现。
// 生产装配（*mysql.AccountRepo）必须有它；没有时 DeviceLoginFrom 退回老路径，
// 只是少了 IP 维度的建号上限——老路径本身不写 registered_ip，按 IP 统计也就无从谈起。
type DeviceRegistrar interface {
	FindOrCreateByDeviceIP(
		ctx context.Context, token, ip string, limit int, since time.Time,
	) (int64, error)
}

// DeviceBinder 是可选的「token 是否已绑定」能力，用于把老设备的续期从建号限速里摘出去。
//
// 与 [DeviceRegistrar] 同样的理由做成可选接口而不是往 AccountRepo 里加方法：
// 单测里的 fake 大量用「嵌入接口 + 只实现用到的方法」，主接口每长一个方法都要补一份。
type DeviceBinder interface {
	DeviceTokenBound(ctx context.Context, token string) (bool, error)
}

// DeviceLogin 设备登录（拿不到来源 IP 的入口）。
//
// 只留给还取不到 r.RemoteAddr 的调用方。没有 IP 就没有 IP 维度：
// 频控与建号上限都只能跳过（见 guardDeviceLogin 里关于空 IP 的说明），
// 换随机 token 批量建号挡不住。能拿到请求的地方应当调 DeviceLoginFrom。
func (s *AccountService) DeviceLogin(ctx context.Context, token string) (Session, error) {
	return s.DeviceLoginFrom(ctx, token, "")
}

// DeviceLoginFrom 设备登录：同一 token 复用账号，首次自动建号并下发 cookie。
//
// 频控与建号上限都排在查库之前：拦的是"批量刷"这件事本身，
// 等账号落库再判断，垃圾数据已经在表里了。
func (s *AccountService) DeviceLoginFrom(ctx context.Context, token, ip string) (Session, error) {
	token = strings.TrimSpace(token)
	if len(token) < 16 || len(token) > 64 {
		// 长度校验在最前面：非法输入不该占用频控额度，
		// 否则一个坏请求就能把同一出口 IP 后面的正常用户挡 10 秒。
		return Session{}, ErrWeakInput
	}
	if err := s.guardDeviceLogin(ctx, token, ip); err != nil {
		return Session{}, err
	}
	id, err := s.deviceAccount(ctx, token, ip)
	if errors.Is(err, mysql.ErrDeviceSignupLimited) {
		return Session{}, ErrDeviceLoginLimited
	}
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

// guardDeviceLogin 按 IP 限次：10 秒一次。
//
// ip 为空时必须整条跳过，不能把空串交给 ratelimit.IP：subjectOr 会把它折叠成
// "ip:unknown"，全站设备登录共用一把钥匙，10 秒里只放行一个人——
// 那比不设限更糟（一次批量刷就能把正常用户全挡在门外）。
//
// 已经绑定账号的老设备不占这份额度。客户端冷启动会先调一次 deviceLogin 续期，
// 用「10 秒一次」去挡它，表现就是「杀掉应用再打开」隔一次掉登录：429 之后
// 客户端拿不到新会话，紧接着的 v1.user/detail 回 401，用户中心两处都弹「请先登录」。
// 这条规则要挡的是「换随机 token 批量建号」，而建号上限另有 deviceSignupLimit 兜底。
func (s *AccountService) guardDeviceLogin(ctx context.Context, token, ip string) error {
	if ip == "" {
		return nil
	}
	if binder, ok := s.repo.(DeviceBinder); ok {
		if bound, err := binder.DeviceTokenBound(ctx, token); err == nil && bound {
			return nil
		}
	}
	rules := []ratelimit.Rule{{
		Key:    ratelimit.IP(scopeDeviceLogin, ip),
		Policy: ratelimit.Policy{Limit: 1, Window: deviceLoginWindow},
	}}
	if err := s.checkThrottle(ctx, rules); err != nil {
		return err
	}
	s.guard.Count(ctx, rules...)
	return nil
}

// deviceAccount 取/建设备账号：仓库支持带 IP 的实现时按 IP 限建号，否则退回老实现。
func (s *AccountService) deviceAccount(ctx context.Context, token, ip string) (int64, error) {
	if ip != "" {
		if reg, ok := s.repo.(DeviceRegistrar); ok {
			return reg.FindOrCreateByDeviceIP(
				ctx, token, ip, deviceSignupLimit, s.now().Add(-deviceSignupWindow))
		}
	}
	return s.repo.FindOrCreateByDevice(ctx, token)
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
