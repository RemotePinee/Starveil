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
//
// 顺序必须是"先插解锁记录，再扣分"：旧实现先扣分再 INSERT IGNORE，冲突时积分已经扣掉、
// 解锁记录被静默丢弃，同一集会被重复付费。现在 RowsAffected=0 即已解锁，直接返回不扣分。
func (r *AccountRepo) UnlockWithPoints(
	ctx context.Context, accountID int64, vodID, episodeNo, cost int,
) (bool, float64, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO shortplay_unlock
 (account_id, vod_id, episode_no, source) VALUES (?,?,?, 'points')`, accountID, vodID, episodeNo)
	if err != nil {
		return false, 0, fmt.Errorf("mysql: 写解锁记录失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return unlockedBalance(ctx, tx, accountID)
	}
	balance, err := addPointsTx(ctx, tx, pointsDelta{
		accountID: accountID, delta: -float64(cost), reason: "unlock",
	})
	if errors.Is(err, ErrInsufficientPoints) {
		// 事务不提交：刚插入的解锁记录随 Rollback 一起撤销，用户不会"扣分没解锁"。
		return unlockedBalance(ctx, tx, accountID)
	}
	if err != nil {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, fmt.Errorf("mysql: 提交解锁失败: %w", err)
	}
	return true, balance, nil
}

// unlockedBalance 返回 (false, 当前余额)：已解锁与余额不足都要把余额带回客户端。
func unlockedBalance(ctx context.Context, tx *sql.Tx, accountID int64) (bool, float64, error) {
	balance, err := balanceTx(ctx, tx, accountID)
	if err != nil {
		return false, 0, err
	}
	return false, balance, nil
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

	// 唯一键 uk_out_result(out_trade_no, result) 是 SSV 的幂等键：
	// 冲突说明同一个 trans_id 已经处理过，直接返回，不再解锁一次。
	res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO payment_log
 (out_trade_no, trade_no, raw, verify_ok, query_ok, result) VALUES (?, '', '{}', 1, 1, 'ssv:accept')`,
		transID)
	if err != nil {
		return fmt.Errorf("mysql: 写 SSV 记录失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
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
