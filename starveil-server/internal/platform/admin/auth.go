// Package admin 实现后台鉴权：口令校验、可吊销令牌、登录频控与审计。
//
// 安全目标（与 docs/security.md 的后台章节对应）：
//  1. 口令比较恒定时间，不给计时侧信道；
//  2. 令牌随机生成、只存哈希，库泄露也无法直接登录；
//  3. 会话可吊销（登出、改密、异常时立即失效）；
//  4. 登录失败按 IP 频控，进程重启不丢（落库）；
//  5. 写操作留审计，记录动作/目标/IP/UA，不记录口令与令牌。
package admin

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/RemotePinee/starveil-server/internal/domain/account"

	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
)

// 令牌与会话策略。
const (
	// SessionTTL 是"无操作多久失效"：每次请求都会把 expires_at 往后推到 now+TTL。
	// 12 小时足够覆盖一个班次；长时间不操作才需要重新登录。
	SessionTTL = 12 * time.Hour
	// MaxLifetime 是会话的绝对上限：即使一直在用，超过这个时间也要重新登录。
	// 防止令牌被长期窃用。
	MaxLifetime = 30 * 24 * time.Hour
	// sessionBytes 是令牌熵：32 字节 = 256 位。
	sessionBytes = 32
)

// 登录频控策略：窗口内失败超过阈值即拒绝（返回 429，而不是继续比对口令）。
const (
	MaxFailures = 5
	FailWindow  = 15 * time.Minute
)

// 错误分类：对外统一回 401/429，对内便于日志与测试断言。
var (
	// ErrUnauthorized 口令错误或会话无效。
	ErrUnauthorized = errors.New("admin: 未授权")
	// ErrTooManyAttempts 触发登录频控。
	ErrTooManyAttempts = errors.New("admin: 尝试过于频繁")
	// ErrTOTPRequired 口令正确，但该账号已启用 TOTP，需要再提交动态码。
	ErrTOTPRequired = errors.New("admin: 需要动态验证码")
	// ErrTOTPInvalid TOTP 动态码错误。
	ErrTOTPInvalid = errors.New("admin: 动态验证码错误")
)

// Store 是会话与审计的持久化契约。
//
// 放在平台层而不是 repo 层：鉴权是基础设施，谁提供存储由调用方决定
// （生产用 MySQL，测试用内存实现），这里只声明需要什么能力。
type Store interface {
	CreateSession(ctx context.Context, s Session) error
	// TouchSession 校验会话有效性：行存在、未过期、未吊销。
	TouchSession(ctx context.Context, tokenHash string, now time.Time) (bool, error)
	RevokeSession(ctx context.Context, tokenHash string) error

	// RecordAttempt 记录一次登录尝试；subject 是计数维度键（ip:x / user:y），
	// ip 单独留存用于取证——反代之后 subject 与真实来源可能不是一回事。
	RecordAttempt(ctx context.Context, subject, ip string, succeeded bool, at time.Time) error
	// CountFailures 统计窗口内某个维度的失败次数。
	CountFailures(ctx context.Context, subject string, since time.Time) (int, error)

	// Audit 记录一次后台写操作（含操作人 id）。
	Audit(ctx context.Context, entry AuditEntry) error

	// AdminByUsername 按用户名取后台账号（含口令哈希与状态）。
	AdminByUsername(ctx context.Context, username string) (AdminUser, error)
	// SeedAdmin 在没有任何管理员时创建第一个账号（引导用）。
	SeedAdmin(ctx context.Context, username, passwordHash string) (bool, error)
	// TouchAdminLogin 记录账号最近登录时间与 IP。
	TouchAdminLogin(ctx context.Context, id int, ip string, at time.Time) error
	// SessionAdminID 取会话所属管理员 id（审计归属）。
	SessionAdminID(ctx context.Context, tokenHash string) (int, error)
}

// AdminUser 是后台账号。
type AdminUser struct {
	ID           int
	Username     string
	PasswordHash string
	TOTPSecret   string
	Status       string
}

// ErrNoAdminSeeded 表示库里没有任何管理员，且没有提供引导口令。
var ErrNoAdminSeeded = errors.New("admin: 尚无管理员账号")

// Session 是落库的一行会话。
type Session struct {
	TokenHash string
	AdminID   int
	IP        string
	UserAgent string
	ExpiresAt time.Time
}

// AuditEntry 是一次后台写操作的审计内容。
//
// 用结构体而不是位置参数：审计字段只会越来越多（操作人、动作、目标、结果、来源），
// 长参数列表很容易在调用处把 target 与 result 传反，而记错的审计等于没审计。
type AuditEntry struct {
	Action    string
	Target    string
	Result    string
	AdminID   int
	IP        string
	UserAgent string
}

// Auth 是后台鉴权器。
//
// 账号在库里（admin_user），不再用环境变量里的单一口令做校验；
// 环境变量只用于首次引导建号，见 Seed。
type Auth struct {
	store Store
	now   func() time.Time
	cache *sessionCache
}

// NewAuth 构造鉴权器。
func NewAuth(store Store) *Auth {
	return &Auth{store: store, now: time.Now, cache: newSessionCache()}
}

// Seed 在没有任何管理员时用给定口令创建第一个账号。
//
// 已经存在账号时直接返回 (false, nil)，不会覆盖——避免每次重启把口令改回去。
func (a *Auth) Seed(ctx context.Context, username, password string) (bool, error) {
	if password == "" {
		return false, nil
	}
	if len(password) < 8 {
		return false, fmt.Errorf("admin: 初始口令至少 8 位")
	}
	hash, err := hashPassword(password)
	if err != nil {
		return false, fmt.Errorf("admin: 生成口令哈希失败: %w", err)
	}
	return a.store.SeedAdmin(ctx, username, hash)
}

// LoginResult 是登录成功后返回给前端的信息。
type LoginResult struct {
	// Token 只在 cookie 之外再发一次给 API 客户端（curl/脚本），
	// 浏览器端用 HttpOnly cookie，不落 localStorage。
	Token     string
	ExpiresAt time.Time
}

// Login 校验账号口令 → 频控 → 建会话。
// Login 校验账号口令 → 频控 → 建会话。
//
// 频控两个维度：IP 挡"一台机器换着号试"，用户名挡"换 IP 撞同一个号"。
// 只按 IP 计数在反代部署下会把所有管理员算成同一个 IP，一个脚本就能把整站锁死；
// 只按用户名计数则会让"打一个字错的号"变成故意锁人，所以两条都要。
func (a *Auth) Login(ctx context.Context, username, password, ip, userAgent string) (LoginResult, error) {
	return a.login(ctx, username, password, "", ip, userAgent)
}

// LoginWithTOTP 在口令之后校验 6 位动态码；未启用 TOTP 的账号忽略该参数。
//
// 先验口令、再验动态码：不存在"只凭动态码登录"的旁路。
func (a *Auth) LoginWithTOTP(
	ctx context.Context, username, password, totpCode, ip, userAgent string,
) (LoginResult, error) {
	return a.login(ctx, username, password, totpCode, ip, userAgent)
}

func (a *Auth) login(
	ctx context.Context, username, password, totpCode, ip, userAgent string,
) (LoginResult, error) {
	now := a.now()
	ipKey, userKey := attemptKey("ip", ip), attemptKey("user", username)
	ipFailures, err := a.store.CountFailures(ctx, ipKey, now.Add(-FailWindow))
	if err != nil {
		return LoginResult{}, fmt.Errorf("admin: 读取频控失败: %w", err)
	}
	userFailures, err := a.store.CountFailures(ctx, userKey, now.Add(-FailWindow))
	if err != nil {
		return LoginResult{}, fmt.Errorf("admin: 读取频控失败: %w", err)
	}
	if ipFailures >= MaxFailures || userFailures >= MaxFailures {
		// 拒绝也记一次，便于事后判断是否持续攻击
		a.recordAttempt(ctx, ipKey, ip, false, now)
		return LoginResult{}, ErrTooManyAttempts
	}

	user, err := a.store.AdminByUsername(ctx, username)
	if err != nil {
		// 账号不存在与口令错误对外表现一致，失败计数也必须一致，
		// 否则"哪个号不存在"会从频控反馈里漏出去，成了用户名枚举。
		return LoginResult{}, a.reject(ctx, ipKey, userKey, ip, now)
	}
	if user.Status != "active" || !verifyHash(password, user.PasswordHash) {
		return LoginResult{}, a.reject(ctx, ipKey, userKey, ip, now)
	}
	if user.TOTPSecret != "" {
		if strings.TrimSpace(totpCode) == "" {
			return LoginResult{}, ErrTOTPRequired
		}
		if !VerifyTOTP(user.TOTPSecret, totpCode, now) {
			a.recordAttempt(ctx, ipKey, ip, false, now)
			a.recordAttempt(ctx, userKey, ip, false, now)
			return LoginResult{}, ErrTOTPInvalid
		}
	}
	a.recordAttempt(ctx, ipKey, ip, true, now)
	a.touchLogin(ctx, user.ID, ip, now)

	raw, err := newToken()
	if err != nil {
		return LoginResult{}, fmt.Errorf("admin: 生成令牌失败: %w", err)
	}
	expires := now.Add(SessionTTL)
	tokenHash := HashToken(raw)
	if err := a.store.CreateSession(ctx, Session{
		TokenHash: tokenHash,
		AdminID:   user.ID,
		IP:        ip,
		UserAgent: truncate(userAgent, 255),
		ExpiresAt: expires,
	}); err != nil {
		return LoginResult{}, fmt.Errorf("admin: 建会话失败: %w", err)
	}
	a.cache.set(tokenHash, user.ID, expires, now)
	return LoginResult{Token: raw, ExpiresAt: expires}, nil
}

// reject 记两个维度的失败并返回未授权。
func (a *Auth) reject(ctx context.Context, ipKey, userKey, ip string, now time.Time) error {
	a.recordAttempt(ctx, ipKey, ip, false, now)
	a.recordAttempt(ctx, userKey, ip, false, now)
	return ErrUnauthorized
}

// recordAttempt 记一次登录尝试；写失败只记日志。
//
// 为什么不能 `_ =` 吞掉：频控落库失败而无人知晓，等于防爆破静默失效——
// 攻击者只要让写入报错（表满、连接池耗尽）就能无限试口令。
func (a *Auth) recordAttempt(ctx context.Context, subject, ip string, succeeded bool, at time.Time) {
	if err := a.store.RecordAttempt(ctx, subject, ip, succeeded, at); err != nil {
		applog.From(ctx).Error("后台登录频控计数写入失败，防爆破可能失效",
			"subject", subject, "err", err.Error())
	}
}

// touchLogin 记录最近登录时间与 IP；失败只记日志，不阻断登录。
func (a *Auth) touchLogin(ctx context.Context, id int, ip string, at time.Time) {
	if err := a.store.TouchAdminLogin(ctx, id, ip, at); err != nil {
		applog.From(ctx).Warn("记录管理员登录信息失败",
			"admin_id", id, "err", err.Error())
	}
}

// attemptKey 拼计数维度键：ip:1.2.3.4 / user:admin。
//
// 空值折叠成 unknown：取不到 IP 时不能变成"谁都不受限"，
// 只能凑成一个更紧的共用桶。
func attemptKey(kind, v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return kind + ":unknown"
	}
	return kind + ":" + v
}

// Authorize 校验令牌；有效返回 nil。
func (a *Auth) Authorize(ctx context.Context, raw string) error {
	if raw == "" {
		return ErrUnauthorized
	}
	if err := a.authorizeCached(ctx, raw); err != nil {
		if errors.Is(err, ErrUnauthorized) {
			return ErrUnauthorized
		}
		return fmt.Errorf("admin: 校验会话失败: %w", err)
	}
	return nil
}

// InvalidateAdmin 立即使指定管理员的已缓存会话失效（改密/停用/删除后调用）。
func (a *Auth) InvalidateAdmin(adminID int) {
	if a != nil {
		a.cache.invalidateAdmin(adminID)
	}
}

// Logout 吊销令牌（幂等）。
func (a *Auth) Logout(ctx context.Context, raw string) error {
	if raw == "" {
		return nil
	}
	hash := HashToken(raw)
	a.cache.deleteToken(hash)
	return a.store.RevokeSession(ctx, hash)
}

// Audit 记录一次后台操作；失败不阻断主流程（由调用方记日志）。
// Audit 记录一次后台操作；失败不阻断主流程（由调用方记日志）。
func (a *Auth) Audit(ctx context.Context, entry AuditEntry) error {
	return a.store.Audit(ctx, entry)
}

// SessionAdminID 返回令牌所属管理员 id（0 表示查不到），审计归属用。
func (a *Auth) SessionAdminID(ctx context.Context, raw string) (int, error) {
	if raw == "" {
		return 0, nil
	}
	hash := HashToken(raw)
	if id, ok := a.cache.adminID(hash, a.now()); ok {
		return id, nil
	}
	id, err := a.store.SessionAdminID(ctx, hash)
	if err != nil {
		return 0, fmt.Errorf("admin: 查询会话归属失败: %w", err)
	}
	return id, nil
}

// HashToken 返回令牌的 SHA-256 十六进制，落库只存它。
func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newToken() (string, error) {
	buf := make([]byte, sessionBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// truncate 按 rune 截断，避免把多字节字符切成两半。
//
// 目标列是 VARCHAR(255)，MySQL 按字符计数；按字节 s[:n] 截断会把中文 UA
// 或 emoji 拦腰切开，落库得到无效 UTF-8（后台展示成乱码，检索也对不上）。
func truncate(s string, n int) string {
	if n <= 0 {
		return ""
	}
	// 先数字符：正常 UA 都在上限以内，这条路径不额外分配
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// hashPassword / verifyHash 复用客户端账号那套 PBKDF2 实现，避免两份口令算法漂移。
func hashPassword(password string) (string, error) { return account.HashPassword(password) }

func verifyHash(password, stored string) bool {
	ok, _, err := account.VerifyPassword(password, stored)
	return err == nil && ok
}

// TOTPStore 是 TOTP 设置所需的额外存储能力。
//
// 单独声明而不是塞进 Store：内存测试实现不需要为了 TOTP 补三个空方法；
// 生产用 MySQL 实现，运行时用类型断言判断是否支持。
type TOTPStore interface {
	AdminByID(ctx context.Context, id int) (AdminUser, error)
	SetAdminTOTP(ctx context.Context, id int, secret string) error
}

// TOTPSetup 是启用 TOTP 时返回给前端的 secret 与 otpauth URL。
// 未启用时每次 GET 生成新的临时 secret；只有 POST 验证通过后才落库。
type TOTPSetup struct {
	Enabled bool   `json:"enabled"`
	Secret  string `json:"secret,omitempty"`
	URL     string `json:"url,omitempty"`
}

var errTOTPUnsupported = errors.New("admin: 存储不支持 TOTP")

// SetupTOTP 返回当前账号的 TOTP 状态；未启用时生成新 secret。
func (a *Auth) SetupTOTP(ctx context.Context, id int) (TOTPSetup, error) {
	store, ok := a.store.(TOTPStore)
	if !ok {
		return TOTPSetup{}, errTOTPUnsupported
	}
	user, err := store.AdminByID(ctx, id)
	if err != nil {
		return TOTPSetup{}, err
	}
	if user.TOTPSecret != "" {
		return TOTPSetup{Enabled: true}, nil
	}
	secret, err := GenerateTOTPSecret()
	if err != nil {
		return TOTPSetup{}, err
	}
	return TOTPSetup{Secret: secret, URL: OTPAuthURL(secret, user.Username, "Starveil")}, nil
}

// EnableTOTP 校验一次性动态码后保存 secret。
func (a *Auth) EnableTOTP(ctx context.Context, id int, secret, code string) error {
	store, ok := a.store.(TOTPStore)
	if !ok {
		return errTOTPUnsupported
	}
	if _, err := decodeTOTPSecret(secret); err != nil {
		return err
	}
	if !VerifyTOTP(secret, code, a.now()) {
		return ErrTOTPInvalid
	}
	return store.SetAdminTOTP(ctx, id, secret)
}

// DisableTOTP 关闭 TOTP；必须再次验证当前口令，防止会话被劫持后直接关掉。
func (a *Auth) DisableTOTP(ctx context.Context, id int, password string) error {
	store, ok := a.store.(TOTPStore)
	if !ok {
		return errTOTPUnsupported
	}
	user, err := store.AdminByID(ctx, id)
	if err != nil {
		return err
	}
	if !verifyHash(password, user.PasswordHash) {
		return ErrUnauthorized
	}
	return store.SetAdminTOTP(ctx, id, "")
}
