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
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"
)

// 令牌与会话策略。
const (
	// SessionTTL 是会话绝对有效期：到期必须重新登录。
	SessionTTL = 12 * time.Hour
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
}

// Session 是落库的一行会话。
type Session struct {
	TokenHash string
	IP        string
	UserAgent string
	ExpiresAt time.Time
}

// Auth 是后台鉴权器。
type Auth struct {
	passwordHash [32]byte
	store        Store
	now          func() time.Time
}

// NewAuth 构造鉴权器。password 来自环境变量，不接受空值。
func NewAuth(password string, store Store) (*Auth, error) {
	if len(password) < 8 {
		return nil, fmt.Errorf("admin: 后台口令至少 8 位")
	}
	return &Auth{
		passwordHash: sha256.Sum256([]byte(password)),
		store:        store,
		now:          time.Now,
	}, nil
}

// LoginResult 是登录成功后返回给前端的信息。
type LoginResult struct {
	// Token 只在 cookie 之外再发一次给 API 客户端（curl/脚本），
	// 浏览器端用 HttpOnly cookie，不落 localStorage。
	Token     string
	ExpiresAt time.Time
}

// Login 校验口令 → 频控 → 建会话。
func (a *Auth) Login(ctx context.Context, password, ip, userAgent string) (LoginResult, error) {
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

	if !a.verifyPassword(password) {
		_ = a.store.RecordAttempt(ctx, ip, false, now)
		return LoginResult{}, ErrUnauthorized
	}
	_ = a.store.RecordAttempt(ctx, ip, true, now)

	raw, err := newToken()
	if err != nil {
		return LoginResult{}, fmt.Errorf("admin: 生成令牌失败: %w", err)
	}
	expires := now.Add(SessionTTL)
	if err := a.store.CreateSession(ctx, Session{
		TokenHash: HashToken(raw),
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

// verifyPassword 恒定时间比较口令摘要。
func (a *Auth) verifyPassword(password string) bool {
	got := sha256.Sum256([]byte(password))
	return hmac.Equal(got[:], a.passwordHash[:])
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
