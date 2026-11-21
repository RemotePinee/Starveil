package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// 后台管理员账号维护。

// AdminAccountRow 是列表里的一行（不含口令）。
type AdminAccountRow struct {
	ID          int    `json:"id"`
	Username    string `json:"username"`
	Status      string `json:"status"`
	LastLoginAt string `json:"last_login_at"`
	LastLoginIP string `json:"last_login_ip"`
	CreatedAt   string `json:"created_at"`
}

// ListAdminUsers 返回全部管理员。
//
//nolint:dupl // 与其它列表 scan 同形，抽泛型会让列映射更难核对
func (s *AdminAuthStore) ListAdminUsers(ctx context.Context) ([]AdminAccountRow, error) {
	rows, err := s.db.db.QueryContext(ctx, `SELECT id, username, status,
 COALESCE(DATE_FORMAT(last_login_at,'%Y-%m-%d %H:%i'),''), last_login_ip,
 DATE_FORMAT(created_at,'%Y-%m-%d') FROM admin_user ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询管理员失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]AdminAccountRow, 0, 8)
	for rows.Next() {
		var u AdminAccountRow
		if err := rows.Scan(&u.ID, &u.Username, &u.Status, &u.LastLoginAt, &u.LastLoginIP, &u.CreatedAt); err != nil {
			return nil, fmt.Errorf("mysql: 扫描管理员失败: %w", err)
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// CreateAdminUser 新建管理员；用户名重复返回错误。
func (s *AdminAuthStore) CreateAdminUser(ctx context.Context, username, passwordHash string) (int, error) {
	res, err := s.db.db.ExecContext(ctx,
		"INSERT INTO admin_user (username, password_hash) VALUES (?, ?)", username, passwordHash)
	if err != nil {
		return 0, fmt.Errorf("mysql: 创建管理员失败: %w", err)
	}
	id, _ := res.LastInsertId()
	return int(id), nil
}

// SetAdminPassword 重置口令，并吊销该管理员的全部会话（改密即下线）。
func (s *AdminAuthStore) SetAdminPassword(ctx context.Context, id int, passwordHash string) error {
	tx, err := s.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// 改密同时清掉 TOTP：手机丢失/换机是最常见的锁死场景，由另一个管理员重置口令后
	// 重新登录再自行绑定新 secret。这是受信任的管理员操作，不是普通用户自助关闭。
	res, err := tx.ExecContext(ctx,
		"UPDATE admin_user SET password_hash = ?, totp_secret = '' WHERE id = ?", passwordHash, id)
	if err != nil {
		return fmt.Errorf("mysql: 重置口令失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE admin_session SET revoked_at = NOW(3) WHERE admin_id = ? AND revoked_at IS NULL", id); err != nil {
		return fmt.Errorf("mysql: 吊销会话失败: %w", err)
	}
	return tx.Commit()
}

// SetAdminStatus 启用/停用；停用时同时吊销会话。
func (s *AdminAuthStore) SetAdminStatus(ctx context.Context, id int, status string) error {
	tx, err := s.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx,
		"UPDATE admin_user SET status = ? WHERE id = ?", status, id); err != nil {
		return fmt.Errorf("mysql: 更新状态失败: %w", err)
	}
	if status != "active" {
		if _, err := tx.ExecContext(ctx,
			"UPDATE admin_session SET revoked_at = NOW(3) WHERE admin_id = ? AND revoked_at IS NULL", id); err != nil {
			return fmt.Errorf("mysql: 吊销会话失败: %w", err)
		}
	}
	return tx.Commit()
}

// CountAdminUsers 返回管理员数量（避免把最后一个管理员停用/删掉）。
func (s *AdminAuthStore) CountAdminUsers(ctx context.Context) (int, error) {
	var n int
	err := s.db.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM admin_user WHERE status = 'active'").Scan(&n)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("mysql: 统计管理员失败: %w", err)
	}
	return n, nil
}

// DeleteAdminUser 删除管理员并吊销其会话。
func (s *AdminAuthStore) DeleteAdminUser(ctx context.Context, id int) error {
	tx, err := s.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, "DELETE FROM admin_user WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("mysql: 删除管理员失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE admin_session SET revoked_at = NOW(3) WHERE admin_id = ? AND revoked_at IS NULL", id); err != nil {
		return fmt.Errorf("mysql: 吊销会话失败: %w", err)
	}
	return tx.Commit()
}
