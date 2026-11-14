package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// 播放地址、剧集解锁、广告 SSV 幂等。

// EpisodeURL 取某一集的播放地址。
func (r *AccountRepo) EpisodeURL(ctx context.Context, vodID, sourceIndex, episodeNo int) (string, error) {
	var url string
	err := r.db.db.QueryRowContext(ctx, `SELECT url FROM vod_episode
 WHERE vod_id = ? AND source_index = ? AND episode_no = ? AND status = 'ready' LIMIT 1`,
		vodID, sourceIndex, episodeNo).Scan(&url)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("mysql: 查询剧集地址失败: %w", err)
	}
	return url, nil
}

// IsUnlocked 判断某集是否已解锁。
func (r *AccountRepo) IsUnlocked(ctx context.Context, accountID int64, vodID, episodeNo int) (bool, error) {
	var n int
	err := r.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM shortplay_unlock
 WHERE account_id = ? AND vod_id = ? AND episode_no = ?`, accountID, vodID, episodeNo).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("mysql: 查询解锁状态失败: %w", err)
	}
	return n > 0, nil
}

// AddUnlock 写解锁记录（唯一键保证幂等）。
func (r *AccountRepo) AddUnlock(ctx context.Context, accountID int64, vodID, episodeNo int, source string) error {
	if _, err := r.db.db.ExecContext(ctx, `INSERT IGNORE INTO shortplay_unlock
 (account_id, vod_id, episode_no, source) VALUES (?,?,?,?)`,
		accountID, vodID, episodeNo, source); err != nil {
		return fmt.Errorf("mysql: 写解锁记录失败: %w", err)
	}
	return nil
}

// UnlockWithPoints 扣积分并解锁（同事务）。
func (r *AccountRepo) UnlockWithPoints(
	ctx context.Context, accountID int64, vodID, episodeNo, cost int,
) (bool, float64, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var points float64
	if err := tx.QueryRowContext(ctx,
		"SELECT points FROM account WHERE id = ? FOR UPDATE", accountID).Scan(&points); err != nil {
		return false, 0, fmt.Errorf("mysql: 读取积分失败: %w", err)
	}
	if points < float64(cost) {
		return false, points, nil
	}
	balance, err := addPointsTx(ctx, tx, accountID, -float64(cost), "unlock", "")
	if err != nil {
		return false, 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO shortplay_unlock
 (account_id, vod_id, episode_no, source) VALUES (?,?,?, 'points')`, accountID, vodID, episodeNo); err != nil {
		return false, 0, fmt.Errorf("mysql: 写解锁记录失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, 0, fmt.Errorf("mysql: 提交解锁失败: %w", err)
	}
	return true, balance, nil
}

// SsvSeen 判断广告平台回调是否已处理过（幂等键 = trans_id）。
func (r *AdminOpsRepo) SsvSeen(ctx context.Context, transID string) (bool, error) {
	var n int
	if err := r.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM payment_log
 WHERE out_trade_no = ? AND result = 'ssv:accept'`, transID).Scan(&n); err != nil {
		return false, fmt.Errorf("mysql: 查询 SSV 记录失败: %w", err)
	}
	return n > 0, nil
}

// RecordSsv 记录一次 SSV 回调并解锁对应剧集。
func (r *AdminOpsRepo) RecordSsv(ctx context.Context, transID string, accountID int64, vodID, episodeNo int) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `INSERT INTO payment_log
 (out_trade_no, trade_no, raw, verify_ok, query_ok, result) VALUES (?, '', '{}', 1, 1, 'ssv:accept')`,
		transID); err != nil {
		return fmt.Errorf("mysql: 写 SSV 记录失败: %w", err)
	}
	if accountID > 0 {
		if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO shortplay_unlock
 (account_id, vod_id, episode_no, source) VALUES (?,?,?, 'ad')`, accountID, vodID, episodeNo); err != nil {
			return fmt.Errorf("mysql: 写解锁记录失败: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("mysql: 提交 SSV 失败: %w", err)
	}
	return nil
}

// SsvSeen / RecordSsv 让账号仓库也能处理广告 SSV：底层是同一张 payment_log，
// 这里只做转发，避免把两个仓库的方法集强行合并。
func (r *AccountRepo) SsvSeen(ctx context.Context, transID string) (bool, error) {
	return NewAdminOpsRepo(r.db).SsvSeen(ctx, transID)
}

// RecordSsv 记录 SSV 并解锁。
func (r *AccountRepo) RecordSsv(ctx context.Context, transID string, accountID int64, vodID, episodeNo int) error {
	return NewAdminOpsRepo(r.db).RecordSsv(ctx, transID, accountID, vodID, episodeNo)
}
