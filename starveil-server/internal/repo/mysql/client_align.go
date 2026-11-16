package mysql

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
)

// 客户端契约补齐所需的数据访问：短信码、设备登录、未读数、分享信息。

// CreateSmsCode 生成并保存验证码（只存哈希）。
func (r *AccountRepo) CreateSmsCode(ctx context.Context, phone, purpose string, ttl time.Duration, ip string) (string, error) {
	code, err := randomCode()
	if err != nil {
		return "", err
	}
	if _, err := r.db.db.ExecContext(ctx, `INSERT INTO sms_code
 (phone, code_hash, purpose, expires_at, ip) VALUES (?,?,?,?,?)`,
		phone, hashCode(code), purpose, time.Now().Add(ttl), ip); err != nil {
		return "", fmt.Errorf("mysql: 保存验证码失败: %w", err)
	}
	return code, nil
}

// VerifySmsCode 校验验证码并标记已用；返回是否通过。
func (r *AccountRepo) VerifySmsCode(ctx context.Context, phone, purpose, code string) (bool, error) {
	var id int64
	err := r.db.db.QueryRowContext(ctx, `SELECT id FROM sms_code
 WHERE phone = ? AND purpose = ? AND code_hash = ? AND used_at IS NULL AND expires_at > NOW(3)
 ORDER BY id DESC LIMIT 1`, phone, purpose, hashCode(code)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("mysql: 校验验证码失败: %w", err)
	}
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE sms_code SET used_at = NOW(3) WHERE id = ?", id); err != nil {
		return false, fmt.Errorf("mysql: 标记验证码已用失败: %w", err)
	}
	return true, nil
}

// CountSmsToday 统计当天某手机号发送次数（频控用）。
func (r *AccountRepo) CountSmsToday(ctx context.Context, phone string, day time.Time) (int, error) {
	var n int
	// 区间条件而不是 DATE(created_at) = ?：函数包住列会让索引失效。
	err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sms_code WHERE phone = ? AND created_at >= ? AND created_at < ?",
		phone, day, day.AddDate(0, 0, 1)).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("mysql: 统计短信次数失败: %w", err)
	}
	return n, nil
}

// FindOrCreateByDevice 设备登录：同一 token 复用账号，首次自动建号。
func (r *AccountRepo) FindOrCreateByDevice(ctx context.Context, token string) (int64, error) {
	var accountID int64
	err := r.db.db.QueryRowContext(ctx,
		"SELECT account_id FROM device WHERE device_token = ? LIMIT 1", token).Scan(&accountID)
	if err == nil {
		return accountID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("mysql: 查询设备失败: %w", err)
	}

	salt, err := randomHex(16)
	if err != nil {
		return 0, err
	}
	username := "dev_" + token[:8]
	res, err := r.db.db.ExecContext(ctx, `INSERT INTO account
 (username, password_hash, session_salt, nickname, status) VALUES (?, '', ?, ?, 'active')`,
		username, salt, username)
	if err != nil {
		return 0, fmt.Errorf("mysql: 设备建号失败: %w", err)
	}
	id, _ := res.LastInsertId()
	if _, err := r.db.db.ExecContext(ctx,
		"INSERT INTO device (account_id, device_token) VALUES (?, ?)", id, token); err != nil {
		return 0, fmt.Errorf("mysql: 绑定设备失败: %w", err)
	}
	return id, nil
}

// SessionSaltAndName 返回 cookie 签名所需的盐与用户名。
func (r *AccountRepo) SessionSaltAndName(ctx context.Context, accountID int64) (string, string, error) {
	var salt, name string
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT session_salt, username FROM account WHERE id = ?", accountID).Scan(&salt, &name); err != nil {
		return "", "", fmt.Errorf("mysql: 读取会话信息失败: %w", err)
	}
	return salt, name, nil
}

// ResetPassword 用验证码重置口令（hash 由服务层生成）。
func (r *AccountRepo) ResetPassword(ctx context.Context, phone, hash string) (int64, error) {
	res, err := r.db.db.ExecContext(ctx,
		"UPDATE account SET password_hash = ? WHERE phone = ? AND deleted_at IS NULL", hash, phone)
	if err != nil {
		return 0, fmt.Errorf("mysql: 重置口令失败: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return 0, ErrNotFound
	}
	return n, nil
}

// UnreadMessages 未读消息条数。
func (r *AdminOpsRepo) UnreadMessages(ctx context.Context, accountID int64) (int, error) {
	var n int
	err := r.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM message m
 WHERE m.published_at IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM message_read r WHERE r.message_id = m.id AND r.account_id = ?)`,
		accountID).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("mysql: 统计未读失败: %w", err)
	}
	return n, nil
}

// SettingString 读取字符串配置（分享地址、提示文案等）。
func (r *AccountRepo) SettingString(ctx context.Context, key, def string) (string, error) {
	var v string
	err := r.db.db.QueryRowContext(ctx, "SELECT value FROM setting WHERE key_name = ?", key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return def, nil
	}
	if err != nil {
		return def, fmt.Errorf("mysql: 读取配置 %s 失败: %w", key, err)
	}
	if v == "" {
		return def, nil
	}
	return v, nil
}

func randomCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", fmt.Errorf("mysql: 生成验证码失败: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func hashCode(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

func randomHex(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("mysql: 生成随机串失败: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// CredentialsByPhone 按手机号取登录所需字段（找回密码后直接登录用）。
func (r *AccountRepo) CredentialsByPhone(ctx context.Context, phone string) (account.Credentials, error) {
	const q = `SELECT id, username, password_hash, session_salt, status, group_id, expires_at
FROM account WHERE phone = ? AND deleted_at IS NULL LIMIT 1`
	return r.scanCredentials(ctx, q, phone)
}
