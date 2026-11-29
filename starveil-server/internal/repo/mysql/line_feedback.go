package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// EpisodeBrokenThreshold 是同一集在同一条线路上被上报失败多少次后置 broken。
//
// 3 次是"换设备/换网络仍然失败"的量级：1-2 次可能是用户自身网络抖动，
// 阈值太高则坏线路会长期占着自动换源的第一顺位。
const EpisodeBrokenThreshold = 3

// EpisodeFailure 是失败上报后的最新状态。
type EpisodeFailure struct {
	FailCount int
	Status    string
}

// ReportLineFailure 记录一次播放失败；达到阈值且当前是 ready 时置 broken。
//
// 失败详情只用于日志排查，不入库（列宽与隐私都不合适）。
func (r *AccountRepo) ReportLineFailure(ctx context.Context, vodID, sid, nid int) (EpisodeFailure, error) {
	res, err := r.db.db.ExecContext(ctx, `UPDATE vod_episode
 SET status = IF(fail_count + 1 >= ? AND status = 'ready', 'broken', status),
     fail_count = fail_count + 1,
     last_fail_at = NOW(3)
 WHERE vod_id = ? AND source_index = ? AND episode_no = ?`,
		EpisodeBrokenThreshold, vodID, sid, nid)
	if err != nil {
		return EpisodeFailure{}, fmt.Errorf("mysql: 记录播放失败失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return EpisodeFailure{}, fmt.Errorf("mysql: 读取失败上报行数失败: %w", err)
	}
	if n == 0 {
		return EpisodeFailure{}, ErrNotFound
	}

	var out EpisodeFailure
	err = r.db.db.QueryRowContext(ctx, `SELECT fail_count, status FROM vod_episode
 WHERE vod_id = ? AND source_index = ? AND episode_no = ?`, vodID, sid, nid).
		Scan(&out.FailCount, &out.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return EpisodeFailure{}, ErrNotFound
	}
	if err != nil {
		return EpisodeFailure{}, fmt.Errorf("mysql: 读取失败计数失败: %w", err)
	}
	return out, nil
}
