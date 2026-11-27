package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/admin"
)

// AdminAuthStore 是后台会话与登录尝试的 MySQL 实现。
//
// IP 一律用 INET6_ATON 存成 VARBINARY(16)：兼容 IPv6、省空间，
// 也避免把 "1.2.3.4 " 这种带空格的字符串当不同 IP 绕过频控。
type AdminAuthStore struct {
	db *DB
}

// NewAdminAuthStore 构造存储。
func NewAdminAuthStore(db *DB) *AdminAuthStore { return &AdminAuthStore{db: db} }

// CreateSession 落一行会话（只存令牌哈希）。
func (s *AdminAuthStore) CreateSession(ctx context.Context, in admin.Session) error {
	_, err := s.db.db.ExecContext(ctx, `INSERT INTO admin_session
 (token_hash, admin_id, ip, user_agent, expires_at) VALUES (?, ?, INET6_ATON(?), ?, ?)`,
		in.TokenHash, in.AdminID, in.IP, in.UserAgent, in.ExpiresAt)
	if err != nil {
		return fmt.Errorf("mysql: 建后台会话失败: %w", err)
	}
	return nil
}

// sessionTouchWriteCooldown 控制后台会话活跃时间戳的落库节流：
// 12 小时滚动过期无需每次请求都持行锁 UPDATE admin_session，30 秒刷新一次即可消除并发心跳锁竞争。
const sessionTouchWriteCooldown = 30 * time.Second

// TouchSession 校验会话有效并节流刷新 last_seen_at。
func (s *AdminAuthStore) TouchSession(ctx context.Context, tokenHash string, now time.Time) (bool, error) {
	_, _, ok, err := s.TouchSessionDetail(ctx, tokenHash, now)
	return ok, err
}

// TouchSessionDetail 一次校验并返回管理员 id 与过期时间，并在超过节流窗口时续期。
func (s *AdminAuthStore) TouchSessionDetail(
	ctx context.Context, tokenHash string, now time.Time,
) (int, time.Time, bool, error) {
	var (
		adminID   int
		createdAt time.Time
		expiresAt time.Time
		lastSeen  sql.NullTime
	)
	err := s.db.db.QueryRowContext(ctx,
		`SELECT admin_id, created_at, expires_at, last_seen_at FROM admin_session
 WHERE token_hash = ? AND revoked_at IS NULL AND expires_at > ?`,
		tokenHash, now).Scan(&adminID, &createdAt, &expiresAt, &lastSeen)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, time.Time{}, false, nil
	}
	if err != nil {
		return 0, time.Time{}, false, fmt.Errorf("mysql: 校验后台会话失败: %w", err)
	}

	if lastSeen.Valid && now.Sub(lastSeen.Time) < sessionTouchWriteCooldown {
		return adminID, expiresAt, true, nil
	}
	renewed := now.Add(admin.SessionTTL)
	if capAt := createdAt.Add(admin.MaxLifetime); renewed.After(capAt) {
		renewed = capAt
	}
	if _, err := s.db.db.ExecContext(ctx,
		"UPDATE admin_session SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?",
		now, renewed, tokenHash); err != nil {
		return 0, time.Time{}, false, fmt.Errorf("mysql: 续期后台会话失败: %w", err)
	}
	return adminID, renewed, true, nil
}

// RevokeSession 吊销会话（幂等：已吊销的再调用不会报错）。
func (s *AdminAuthStore) RevokeSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.db.ExecContext(ctx,
		"UPDATE admin_session SET revoked_at = CURRENT_TIMESTAMP(3) WHERE token_hash = ? AND revoked_at IS NULL",
		tokenHash)
	if err != nil {
		return fmt.Errorf("mysql: 吊销后台会话失败: %w", err)
	}
	return nil
}

// RecordAttempt 记录一次登录尝试。
//
// subject 是计数维度键（ip:x / user:y）；ip 列单独留存原始地址用于取证——
// 反代部署下 subject 可能来自转发头，而 ip 是直连地址，两者要能对上。
func (s *AdminAuthStore) RecordAttempt(
	ctx context.Context, subject, ip string, succeeded bool, at time.Time,
) error {
	_, err := s.db.db.ExecContext(ctx,
		"INSERT INTO admin_login_attempt (subject, ip, succeeded, created_at) VALUES (?, INET6_ATON(?), ?, ?)",
		subject, ip, succeeded, at)
	if err != nil {
		return fmt.Errorf("mysql: 记录登录尝试失败: %w", err)
	}
	return nil
}

// CountFailures 统计窗口内某个维度的失败次数。
func (s *AdminAuthStore) CountFailures(ctx context.Context, subject string, since time.Time) (int, error) {
	var n int
	err := s.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admin_login_attempt
 WHERE subject = ? AND succeeded = 0 AND created_at >= ?`, subject, since).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("mysql: 统计登录失败失败: %w", err)
	}
	return n, nil
}

// CleanupExpired 清理过期会话与旧计数记录（由定时任务调用）。
//
// 客户端频控表 auth_attempt 也在这里清：它是追加型的，不清会一直长。
// 保留 48 小时——必须大于最长窗口（全站短信日配额 24 小时），
// 清早了会让配额提前重置。
func (s *AdminAuthStore) CleanupExpired(ctx context.Context, now time.Time) error {
	if _, err := s.db.db.ExecContext(ctx, "DELETE FROM admin_session WHERE expires_at < ?", now); err != nil {
		return fmt.Errorf("mysql: 清理过期会话失败: %w", err)
	}
	if _, err := s.db.db.ExecContext(ctx,
		"DELETE FROM admin_login_attempt WHERE created_at < ?", now.Add(-7*24*time.Hour)); err != nil {
		return fmt.Errorf("mysql: 清理登录尝试失败: %w", err)
	}
	if _, err := s.db.db.ExecContext(ctx,
		"DELETE FROM auth_attempt WHERE created_at < ?", now.Add(-48*time.Hour)); err != nil {
		return fmt.Errorf("mysql: 清理客户端频控记录失败: %w", err)
	}
	return nil
}

// 编译期断言：满足鉴权层所需契约。
var _ admin.Store = (*AdminAuthStore)(nil)

// Audit 写入一条后台操作审计（含操作人 id）。
func (s *AdminAuthStore) Audit(ctx context.Context, entry admin.AuditEntry) error {
	_, err := s.db.db.ExecContext(ctx, `INSERT INTO admin_audit
 (admin_id, action, target, result, ip, user_agent) VALUES (?, ?, ?, ?, INET6_ATON(?), ?)`,
		entry.AdminID, entry.Action, entry.Target, entry.Result, entry.IP, entry.UserAgent)
	if err != nil {
		return fmt.Errorf("mysql: 写审计失败: %w", err)
	}
	return nil
}

// AdminByUsername 按用户名取后台账号。
func (s *AdminAuthStore) AdminByUsername(ctx context.Context, username string) (admin.AdminUser, error) {
	var u admin.AdminUser
	err := s.db.db.QueryRowContext(ctx,
		"SELECT id, username, password_hash, totp_secret, status FROM admin_user WHERE username = ?", username).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.TOTPSecret, &u.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return admin.AdminUser{}, admin.ErrUnauthorized
	}
	if err != nil {
		return admin.AdminUser{}, fmt.Errorf("mysql: 查询管理员失败: %w", err)
	}
	return u, nil
}

// AdminByID 按 id 取后台账号（TOTP 设置用）。
func (s *AdminAuthStore) AdminByID(ctx context.Context, id int) (admin.AdminUser, error) {
	var u admin.AdminUser
	err := s.db.db.QueryRowContext(ctx,
		"SELECT id, username, password_hash, totp_secret, status FROM admin_user WHERE id = ?", id).
		Scan(&u.ID, &u.Username, &u.PasswordHash, &u.TOTPSecret, &u.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return admin.AdminUser{}, admin.ErrUnauthorized
	}
	if err != nil {
		return admin.AdminUser{}, fmt.Errorf("mysql: 查询管理员失败: %w", err)
	}
	return u, nil
}

// SetAdminTOTP 写入/清空管理员的 TOTP secret。
func (s *AdminAuthStore) SetAdminTOTP(ctx context.Context, id int, secret string) error {
	if _, err := s.db.db.ExecContext(ctx,
		"UPDATE admin_user SET totp_secret = ? WHERE id = ?", secret, id); err != nil {
		return fmt.Errorf("mysql: 更新 TOTP 失败: %w", err)
	}
	return nil
}

// SeedAdmin 表里没有任何管理员时创建第一个账号。
func (s *AdminAuthStore) SeedAdmin(ctx context.Context, username, passwordHash string) (bool, error) {
	var n int
	if err := s.db.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM admin_user").Scan(&n); err != nil {
		return false, fmt.Errorf("mysql: 统计管理员失败: %w", err)
	}
	if n > 0 {
		return false, nil
	}
	if _, err := s.db.db.ExecContext(ctx,
		"INSERT INTO admin_user (username, password_hash) VALUES (?, ?)", username, passwordHash); err != nil {
		return false, fmt.Errorf("mysql: 创建管理员失败: %w", err)
	}
	return true, nil
}

// TouchAdminLogin 记录最近登录时间与 IP。
func (s *AdminAuthStore) TouchAdminLogin(ctx context.Context, id int, ip string, at time.Time) error {
	if _, err := s.db.db.ExecContext(ctx,
		"UPDATE admin_user SET last_login_at = ?, last_login_ip = ? WHERE id = ?", at, ip, id); err != nil {
		return fmt.Errorf("mysql: 更新登录信息失败: %w", err)
	}
	return nil
}

// SessionAdminID 返回会话所属管理员 id（0 表示老会话）。
func (s *AdminAuthStore) SessionAdminID(ctx context.Context, tokenHash string) (int, error) {
	var id int
	err := s.db.db.QueryRowContext(ctx,
		"SELECT admin_id FROM admin_session WHERE token_hash = ?", tokenHash).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("mysql: 查询会话归属失败: %w", err)
	}
	return id, nil
}
