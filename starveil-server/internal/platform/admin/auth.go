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
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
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

	RecordAttempt(ctx context.Context, ip string, succeeded bool, at time.Time) error
	// CountFailures 统计窗口内的失败次数（按 IP）。
	CountFailures(ctx context.Context, ip string, since time.Time) (int, error)

	// Audit 记录一次后台写操作（动作 / 目标 / 结果 / 来源）。
	Audit(ctx context.Context, action, target, result, ip, userAgent string) error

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

// Auth 是后台鉴权器。
//
// 账号在库里（admin_user），不再用环境变量里的单一口令做校验；
// 环境变量只用于首次引导建号，见 Seed。
type Auth struct {
	store Store
	now   func() time.Time
}

// NewAuth 构造鉴权器。
func NewAuth(store Store) *Auth {
	return &Auth{store: store, now: time.Now}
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
func (a *Auth) Login(ctx context.Context, username, password, ip, userAgent string) (LoginResult, error) {
	now := a.now()
	failures, err := a.store.CountFailures(ctx, ip, now.Add(-FailWindow))
	if err != nil {
		return LoginResult{}, fmt.Errorf("admin: 读取频控失败: %w", err)
	}
	if failures >= MaxFailures {
		// 记录一次拒绝尝试，便于事后判断是否持续攻击
		_ = a.store.RecordAttempt(ctx, ip, false, now)
		return LoginResult{}, ErrTooManyAttempts
	}

	user, err := a.store.AdminByUsername(ctx, username)
	if err != nil {
		// 账号不存在与口令错误对外表现一致，避免枚举用户名
		_ = a.store.RecordAttempt(ctx, ip, false, now)
		return LoginResult{}, ErrUnauthorized
	}
	if user.Status != "active" || !verifyHash(password, user.PasswordHash) {
		_ = a.store.RecordAttempt(ctx, ip, false, now)
		return LoginResult{}, ErrUnauthorized
	}
	_ = a.store.RecordAttempt(ctx, ip, true, now)
	_ = a.store.TouchAdminLogin(ctx, user.ID, ip, now)

	raw, err := newToken()
	if err != nil {
		return LoginResult{}, fmt.Errorf("admin: 生成令牌失败: %w", err)
	}
	expires := now.Add(SessionTTL)
	if err := a.store.CreateSession(ctx, Session{
		TokenHash: HashToken(raw),
		AdminID:   user.ID,
		IP:        ip,
		UserAgent: truncate(userAgent, 255),
		ExpiresAt: expires,
	}); err != nil {
		return LoginResult{}, fmt.Errorf("admin: 建会话失败: %w", err)
	}
	return LoginResult{Token: raw, ExpiresAt: expires}, nil
}

// Authorize 校验令牌；有效返回 nil。
func (a *Auth) Authorize(ctx context.Context, raw string) error {
	if raw == "" {
		return ErrUnauthorized
	}
	ok, err := a.store.TouchSession(ctx, HashToken(raw), a.now())
	if err != nil {
		return fmt.Errorf("admin: 校验会话失败: %w", err)
	}
	if !ok {
		return ErrUnauthorized
	}
	return nil
}

// Logout 吊销令牌（幂等）。
func (a *Auth) Logout(ctx context.Context, raw string) error {
	if raw == "" {
		return nil
	}
	return a.store.RevokeSession(ctx, HashToken(raw))
}

// Audit 记录一次后台操作；失败不阻断主流程（由调用方记日志）。
func (a *Auth) Audit(ctx context.Context, action, target, result, ip, userAgent string) error {
	return a.store.Audit(ctx, action, target, result, ip, userAgent)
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

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// hashPassword / verifyHash 复用客户端账号那套 PBKDF2 实现，避免两份口令算法漂移。
func hashPassword(password string) (string, error) { return account.HashPassword(password) }

func verifyHash(password, stored string) bool {
	ok, _, err := account.VerifyPassword(password, stored)
	return err == nil && ok
}
