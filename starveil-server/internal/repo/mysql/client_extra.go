package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// 播放地址、剧集解锁、广告 SSV 幂等。
//
// 解锁记录表 = episode_unlock（0054 迁移由 shortplay_unlock 改名而来）。
//
// 表存的是「账号 × 影片 × 集号」，不区分内容形态：正片付费墙、短剧、广告解锁
// 都写这一张表、共用唯一键 uk_account_ep(account_id, vod_id, episode_no)。
// 名字里的 shortplay 已经去掉——它是通用表，不是短剧专用；按内容形态分表会让
// 同一集在两条路径上各有一份状态，用户付了钱另一边仍显示未解锁。
//
// 解锁键里刻意不含线路 source_index，这是产品决策，不是漏写：
//  1. 用户买的是「这一集的内容」，不是「这条线路」。线路只是同一集的不同播放地址，
//     换条线路就要重新付钱，在用户看来是重复计费，也是客服解释不清的缺陷；
//  2. 采集会重排线路，source_index 随采集源给的地址列表变化。按线路记账的话，
//     一次采集就能让老用户买过的集失效——内容还在，键却对不上了。
// 所以 IsUnlocked / AddUnlock / UnlockWithPoints 只认 (account_id, vod_id, episode_no)，
// 任一线路的同一集都命中同一条记录。
//
// 如果以后真要按线路收费（例如不同清晰度单独定价），三件事必须同时做完，
// 缺一件都会让老用户的已购记录静默失效：
//  1. 迁移加 source_index 列，并给历史行回填 0：0 表示「全线路」，
//     回填 0 等于把已购内容按原语义保留下来，而不是解释成「只买了 0 号线路」；
//  2. 唯一键改成 (account_id, vod_id, episode_no, source_index)，
//     否则同一集买两条线路会被旧唯一键挡住；
//  3. IsUnlocked 的匹配从等值改成 `source_index = ? OR source_index = 0`，
//     让历史的全线路记录仍然命中任意线路。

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
//
// episodeNo 与 vod_episode.episode_no 同口径，从 1 起，不是 0 起的列表下标。
// 不传线路：解锁键不含 source_index，任一线路的同一集都算已解锁（见上方表注释）。
func (r *AccountRepo) IsUnlocked(ctx context.Context, accountID int64, vodID, episodeNo int) (bool, error) {
	var n int
	err := r.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM episode_unlock
 WHERE account_id = ? AND vod_id = ? AND episode_no = ?`, accountID, vodID, episodeNo).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("mysql: 查询解锁状态失败: %w", err)
	}
	return n > 0, nil
}

// AddUnlock 写解锁记录（唯一键保证幂等）。
//
// source 记的是解锁途径（ad/points/vip/card），不是线路，也不参与唯一键：
// 同一集不管从哪条路径解锁，只留一行。episodeNo 从 1 起；重复解锁靠
// INSERT IGNORE 静默返回，调用方不需要先查再写。
func (r *AccountRepo) AddUnlock(ctx context.Context, accountID int64, vodID, episodeNo int, source string) error {
	if _, err := r.db.db.ExecContext(ctx, `INSERT IGNORE INTO episode_unlock
 (account_id, vod_id, episode_no, source) VALUES (?,?,?,?)`,
		accountID, vodID, episodeNo, source); err != nil {
		return fmt.Errorf("mysql: 写解锁记录失败: %w", err)
	}
	return nil
}

// UnlockWithPoints 扣积分并解锁（同事务）。
//
// episodeNo 从 1 起；不含线路，买一集即全线路可看（见上方表注释）。
// cost 是调用方按影片定价算好的扣减额，单位是积分。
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

	res, err := tx.ExecContext(ctx, `INSERT IGNORE INTO episode_unlock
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
		if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO episode_unlock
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
