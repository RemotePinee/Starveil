package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

// MergeCandidateRow 是后台候选列表的一行。
type MergeCandidateRow struct {
	ID        int64          `json:"id"`
	Kind      string         `json:"kind"`
	VodAID    int            `json:"vod_a_id"`
	VodBID    int            `json:"vod_b_id"`
	NameA     string         `json:"vod_a_name"`
	NameB     string         `json:"vod_b_name"`
	Score     int            `json:"score"`
	Evidence  sql.NullString `json:"evidence"`
	RunID     sql.NullString `json:"run_id"`
	Status    string         `json:"status"`
	CreatedAt time.Time      `json:"created_at"`
}

// candidateFilter 拼出候选筛选条件并统计总数。
func (r *AdminOpsRepo) candidateFilter(ctx context.Context, kind, status string) (string, []any, int, error) {
	where := []string{"1=1"}
	args := make([]any, 0, 2)
	if kind == "cross" || kind == "same" {
		where = append(where, "c.kind = ?")
		args = append(args, kind)
	}
	if status != "" {
		where = append(where, "c.status = ?")
		args = append(args, status)
	}
	cond := strings.Join(where, " AND ")
	var total int
	//nolint:gosec // cond 只由本函数的常量片段拼成，值全部走参数
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM vod_merge_candidate c WHERE "+cond, args...).Scan(&total); err != nil {
		return "", nil, 0, fmt.Errorf("mysql: 统计候选失败: %w", err)
	}
	return cond, args, total, nil
}

// ListMergeCandidates 列出归并候选；kind/status 空表示不过滤。
func (r *AdminOpsRepo) ListMergeCandidates(ctx context.Context, kind, status string, limit, offset int) ([]MergeCandidateRow, int, error) {
	cond, args, total, err := r.candidateFilter(ctx, kind, status)
	if err != nil {
		return nil, 0, err
	}
	//nolint:gosec // cond 只由 candidateFilter 的常量片段拼成，值全部走参数
	rows, err := r.db.db.QueryContext(ctx, `SELECT c.id, c.kind, c.vod_a_id, c.vod_b_id,
 COALESCE(a.name, ''), COALESCE(b.name, ''), c.score, c.evidence, c.run_id, c.status, c.created_at
 FROM vod_merge_candidate c
 LEFT JOIN vod a ON a.id = c.vod_a_id
 LEFT JOIN vod b ON b.id = c.vod_b_id
 WHERE `+cond+` ORDER BY c.score DESC, c.id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询候选失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]MergeCandidateRow, 0, limit)
	for rows.Next() {
		var row MergeCandidateRow
		if err := rows.Scan(&row.ID, &row.Kind, &row.VodAID, &row.VodBID, &row.NameA, &row.NameB,
			&row.Score, &row.Evidence, &row.RunID, &row.Status, &row.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描候选失败: %w", err)
		}
		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("mysql: 遍历候选失败: %w", err)
	}
	return out, total, nil
}

// ErrCandidateNotPending 表示候选已处理过（merged/rejected），不能再驳回。
var ErrCandidateNotPending = errors.New("mysql: 候选不是待处理状态")

// RejectMergeCandidate 把 pending 候选标记为 rejected，记录处理人与理由。
func (r *AdminOpsRepo) RejectMergeCandidate(ctx context.Context, id int64, reason, operator string) error {
	var status string
	err := r.db.db.QueryRowContext(ctx,
		"SELECT status FROM vod_merge_candidate WHERE id = ?", id).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("mysql: 读取候选状态失败: %w", err)
	}
	if status != "pending" {
		return fmt.Errorf("%w: 当前状态 %s", ErrCandidateNotPending, status)
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE vod_merge_candidate
 SET status = 'rejected', decided_by = ?, decided_at = NOW(3), reason = ?
 WHERE id = ? AND status = 'pending'`, operator, reason, id); err != nil {
		return fmt.Errorf("mysql: 驳回候选失败: %w", err)
	}
	return nil
}
