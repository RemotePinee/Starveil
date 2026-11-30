package mysql

import (
	"context"
	"errors"
	"fmt"
)

// 合并参数/状态不合法。handler 分别映射到 400 与 409。
var (
	ErrMergeBlocked   = errors.New("mysql: 作品不可合并")
	ErrMergeChain     = errors.New("mysql: 合并链已变化，不能拆分")
	ErrWeakMergeInput = errors.New("mysql: 合并参数不合法")
)

// mergeConflicts 统计承认唯一键冲突的引用：这些行在合并时会被去重（删掉一条），
// 必须提前告诉操作员，别等拆分时才发现个人数据少了一份。
func (r *AdminOpsRepo) mergeConflicts(ctx context.Context, targetID, mergedID int) ([]string, error) {
	checks := []struct {
		table string
		sql   string
	}{
		// favorite 唯一键 (account_id, vod_id)；play_log 唯一键已改 (account_id, vod_id, episode_no)。
		{"favorite", `SELECT COUNT(*) FROM favorite f
 JOIN favorite t ON t.account_id = f.account_id AND t.vod_id = ? WHERE f.vod_id = ?`},
		{"play_log", `SELECT COUNT(*) FROM play_log f
 JOIN play_log t ON t.account_id = f.account_id AND t.episode_no = f.episode_no AND t.vod_id = ?
 WHERE f.vod_id = ?`},
		// 唯一键 (account_id, vod_id, episode_no)：同账号同集两边都解锁 → 取并集，重复一条。
		{"episode_unlock", `SELECT COUNT(*) FROM episode_unlock f
 JOIN episode_unlock t ON t.account_id = f.account_id AND t.episode_no = f.episode_no AND t.vod_id = ?
 WHERE f.vod_id = ?`},
		// 主键 (vod_id, day)：播放次数相加，不丢数据，但会改变当天数值。
		{"vod_play_daily", `SELECT COUNT(*) FROM vod_play_daily f
 JOIN vod_play_daily t ON t.day = f.day AND t.vod_id = ? WHERE f.vod_id = ?`},
		{"home_block_vod", `SELECT COUNT(*) FROM home_block_vod f
 JOIN home_block_vod t ON t.block_id = f.block_id AND t.vod_id = ? WHERE f.vod_id = ?`},
		{"topic_vod", `SELECT COUNT(*) FROM topic_vod f
 JOIN topic_vod t ON t.topic_id = f.topic_id AND t.vod_id = ? WHERE f.vod_id = ?`},
	}
	var out []string
	for _, c := range checks {
		var n int
		//nolint:gosec // SQL 来自本函数的常量清单
		if err := r.db.db.QueryRowContext(ctx, c.sql, targetID, mergedID).Scan(&n); err != nil {
			return nil, fmt.Errorf("mysql: 统计 %s 冲突失败: %w", c.table, err)
		}
		if n > 0 {
			out = append(out, fmt.Sprintf("%s:%d 行会被去重/合并", c.table, n))
		}
	}
	// 主键就是 vod_id 的表：两边都有行时只能留一份（拆分会归档被删行）。
	for _, table := range []string{"trailer_cutout", "trailer_pick"} {
		var n int
		//nolint:gosec // 表名来自本函数的常量清单
		if err := r.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+table+`
 WHERE vod_id IN (?, ?)`, targetID, mergedID).Scan(&n); err != nil {
			return nil, fmt.Errorf("mysql: 统计 %s 冲突失败: %w", table, err)
		}
		if n == 2 {
			out = append(out, table+":1 行会被覆盖（拆分时按归档还原）")
		}
	}
	return out, nil
}
