package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/RemotePinee/starveil-server/internal/platform/ratelimit"
)

// AttemptStore 是 ratelimit.Store 的 MySQL 实现。
//
// 表 auth_attempt 是追加型的：每来一次请求写一行，判定时按"窗口内的行数"
// 算。追加写入没有读改写竞争，多进程并存也不会互相覆盖计数；
// 旧行由 AdminAuthStore.CleanupExpired 按天清理。
type AttemptStore struct {
	db *DB
}

// NewAttemptStore 构造计数存储。
func NewAttemptStore(db *DB) *AttemptStore { return &AttemptStore{db: db} }

// 编译期断言：满足频控层所需契约。
var _ ratelimit.Store = (*AttemptStore)(nil)

// AttemptStat 取窗口内的总数、失败数与最近失败时间。
//
// 一次聚合取三样，避免每个维度两次往返：登录要查 IP 与用户名两个维度，
// 分成两次查询就是四趟 SQL。
func (s *AttemptStore) AttemptStat(
	ctx context.Context, key ratelimit.Key, since time.Time,
) (ratelimit.Stat, error) {
	var (
		total, failed int
		lastFailed    sql.NullTime
	)
	err := s.db.db.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(succeeded = 0), 0),
 MAX(CASE WHEN succeeded = 0 THEN created_at END)
FROM auth_attempt WHERE scope = ? AND subject = ? AND created_at >= ?`,
		string(key.Scope), key.Subject, since).Scan(&total, &failed, &lastFailed)
	if err != nil {
		return ratelimit.Stat{}, fmt.Errorf("mysql: 统计频控计数失败: %w", err)
	}
	stat := ratelimit.Stat{Total: total, Failed: failed}
	if lastFailed.Valid {
		stat.LastFailedAt = lastFailed.Time
	}
	return stat, nil
}

// RecordAttempt 追加一行计数。
func (s *AttemptStore) RecordAttempt(
	ctx context.Context, key ratelimit.Key, succeeded bool, at time.Time,
) error {
	if _, err := s.db.db.ExecContext(ctx,
		"INSERT INTO auth_attempt (scope, subject, succeeded, created_at) VALUES (?,?,?,?)",
		string(key.Scope), key.Subject, succeeded, at); err != nil {
		return fmt.Errorf("mysql: 写频控计数失败: %w", err)
	}
	return nil
}

// ClearAttempts 清掉某维度的计数（成功登录后放行）。
func (s *AttemptStore) ClearAttempts(ctx context.Context, key ratelimit.Key) error {
	if _, err := s.db.db.ExecContext(ctx,
		"DELETE FROM auth_attempt WHERE scope = ? AND subject = ?",
		string(key.Scope), key.Subject); err != nil {
		return fmt.Errorf("mysql: 清理频控计数失败: %w", err)
	}
	return nil
}
