package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/account"
)

// ErrAccountNotFound 表示账号不存在。
var ErrAccountNotFound = errors.New("mysql: 账号不存在")

// AccountRepo 是账号域的数据访问。
type AccountRepo struct {
	db *DB
}

// NewAccountRepo 构造仓库。
func NewAccountRepo(db *DB) *AccountRepo { return &AccountRepo{db: db} }

// Credentials 按用户名取登录所需字段。
func (r *AccountRepo) Credentials(ctx context.Context, username string) (account.Credentials, error) {
	const q = `SELECT id, username, password_hash, session_salt, status, group_id, expires_at
FROM account WHERE username = ? AND deleted_at IS NULL`
	return r.scanCredentials(ctx, q, username)
}

// CredentialsByID 按 id 取登录所需字段（设备登录与 cookie 校验用）。
func (r *AccountRepo) CredentialsByID(ctx context.Context, id int64) (account.Credentials, error) {
	const q = `SELECT id, username, password_hash, session_salt, status, group_id, expires_at
FROM account WHERE id = ? AND deleted_at IS NULL`
	return r.scanCredentials(ctx, q, id)
}

func (r *AccountRepo) scanCredentials(ctx context.Context, q string, arg any) (account.Credentials, error) {
	var (
		c         account.Credentials
		status    string
		expiresAt sql.NullTime
	)
	err := r.db.db.QueryRowContext(ctx, q, arg).Scan(
		&c.ID, &c.Username, &c.PasswordHash, &c.SessionSalt, &status, &c.GroupID, &expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return account.Credentials{}, ErrAccountNotFound
	}
	if err != nil {
		return account.Credentials{}, fmt.Errorf("mysql: 查询账号失败: %w", err)
	}
	c.Status = account.Status(status)
	if expiresAt.Valid {
		c.ExpiresAt = expiresAt.Time
	}
	return c, nil
}

// Profile 返回对外账号视图。
func (r *AccountRepo) Profile(ctx context.Context, id int64, now time.Time) (account.Account, error) {
	var (
		a         account.Account
		status    string
		points    float64
		expiresAt sql.NullTime
		createdAt time.Time
	)
	const q = `SELECT id, group_id, username, nickname, avatar, email, phone, status,
 points, expires_at, created_at FROM account WHERE id = ? AND deleted_at IS NULL`
	err := r.db.db.QueryRowContext(ctx, q, id).Scan(
		&a.ID, &a.GroupID, &a.Username, &a.Nickname, &a.Avatar, &a.Email, &a.Phone,
		&status, &points, &expiresAt, &createdAt)
	if errors.Is(err, sql.ErrNoRows) {
		return account.Account{}, ErrAccountNotFound
	}
	if err != nil {
		return account.Account{}, fmt.Errorf("mysql: 查询账号资料失败: %w", err)
	}
	a.Status = account.Status(status)
	a.Points = points
	a.CreatedAt = createdAt
	if expiresAt.Valid {
		a.ExpiresAt = expiresAt.Time
	}
	a.IsVIP = account.IsVIP(a.GroupID, a.ExpiresAt, now)
	return a, nil
}

// Create 新建账号，返回 id。
//
// 唯一键冲突由调用方翻译成"用户名已存在"，这里只透传错误。
func (r *AccountRepo) Create(ctx context.Context, in CreateAccountInput) (int64, error) {
	res, err := r.db.db.ExecContext(ctx, `INSERT INTO account
 (username, password_hash, session_salt, nickname, phone, status, registered_ip)
 VALUES (?,?,?,?,?, 'active', ?)`,
		in.Username, in.PasswordHash, in.SessionSalt, in.Nickname, in.Phone, in.IP)
	if err != nil {
		return 0, fmt.Errorf("mysql: 建号失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取新账号 id 失败: %w", err)
	}
	return id, nil
}

// CreateAccountInput 是建号所需字段。
type CreateAccountInput struct {
	Username     string
	PasswordHash string
	SessionSalt  string
	Nickname     string
	Phone        string
	IP           string
}

// UpdatePasswordHash 覆盖口令哈希（旧 md5 登录后升级用）。
func (r *AccountRepo) UpdatePasswordHash(ctx context.Context, id int64, hash string) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE account SET password_hash = ? WHERE id = ?", hash, id); err != nil {
		return fmt.Errorf("mysql: 更新口令失败: %w", err)
	}
	return nil
}

// TouchLogin 记录登录时间与 IP。
func (r *AccountRepo) TouchLogin(ctx context.Context, id int64, ip string, at time.Time) error {
	if _, err := r.db.db.ExecContext(ctx, `UPDATE account SET
 last_login_at = ?, last_login_ip = ?, login_count = login_count + 1 WHERE id = ?`, at, ip, id); err != nil {
		return fmt.Errorf("mysql: 更新登录信息失败: %w", err)
	}
	return nil
}

// UpdateNickname 只允许改昵称（白名单，与旧接口 v1.user/index 一致）。
func (r *AccountRepo) UpdateNickname(ctx context.Context, id int64, nickname string) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE account SET nickname = ? WHERE id = ?", nickname, id); err != nil {
		return fmt.Errorf("mysql: 更新昵称失败: %w", err)
	}
	return nil
}
