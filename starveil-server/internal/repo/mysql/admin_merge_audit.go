package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// MergeAuditRow 是合并审计列表的一行。
//
// vod_merge_log 是「一次合并请求 × 被并 vod」一行：同一 request_id 合并多条时会有多行，
// 每行的 id 就是可单独拆分的单位（与 POST collect/merge/split 的 merge_id 一致）。
// merged_vod_ids 保持数组形状，前端按「一组被并作品」展示；当前一条日志只搬一个源作品。
type MergeAuditRow struct {
	MergeID      int64      `json:"merge_id"`
	RequestID    string     `json:"request_id"`
	TargetVodID  int        `json:"target_vod_id"`
	TargetName   string     `json:"target_name"`
	MergedVodIDs []int      `json:"merged_vod_ids"`
	Operator     string     `json:"operator"`
	CreatedAt    time.Time  `json:"created_at"`
	UndoneAt     *time.Time `json:"undone_at,omitempty"`
}

// ListMergeAudits 按时间倒序列出合并记录；split_at 非空表示已拆回，作为 undone_at 返回。
func (r *AdminOpsRepo) ListMergeAudits(ctx context.Context, limit, offset int) ([]MergeAuditRow, int, error) {
	var total int
	if err := r.db.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM vod_merge_log").Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计合并记录失败: %w", err)
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT l.id, l.request_id, l.target_vod_id, COALESCE(v.name, ''),
 l.merged_vod_id, l.operator, l.created_at, l.split_at
 FROM vod_merge_log l
 LEFT JOIN vod v ON v.id = l.target_vod_id
 ORDER BY l.created_at DESC, l.id DESC LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询合并记录失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]MergeAuditRow, 0, limit)
	for rows.Next() {
		var (
			row      MergeAuditRow
			mergedID int
			splitAt  sql.NullTime
		)
		if err := rows.Scan(&row.MergeID, &row.RequestID, &row.TargetVodID, &row.TargetName,
			&mergedID, &row.Operator, &row.CreatedAt, &splitAt); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描合并记录失败: %w", err)
		}
		row.MergedVodIDs = []int{mergedID}
		if splitAt.Valid {
			at := splitAt.Time
			row.UndoneAt = &at
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("mysql: 遍历合并记录失败: %w", err)
	}
	return out, total, nil
}
