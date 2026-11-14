package mysql

import (
	"context"
	"fmt"
	"time"
)

// AdminWithdrawRow 是后台提现列表的一行（带用户名）。
type AdminWithdrawRow struct {
	ID          int64   `json:"id"`
	Username    string  `json:"username"`
	Amount      float64 `json:"amount"`
	Method      string  `json:"method"`
	AccountInfo string  `json:"account_info"`
	Realname    string  `json:"realname"`
	Status      string  `json:"status"`
	Remark      string  `json:"remark"`
	CreatedAt   string  `json:"created_at"`
}

// AdminListWithdraws 分页查提现申请。
func (r *AdminOpsRepo) AdminListWithdraws(
	ctx context.Context, status string, page, limit int,
) ([]AdminWithdrawRow, int, error) {
	cond := "1=1"
	args := make([]any, 0, 3)
	if status != "" {
		cond = "w.status = ?"
		args = append(args, status)
	}

	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM withdraw w WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计提现失败: %w", err)
	}

	args = append(args, limit, (page-1)*limit)
	rows, err := r.db.db.QueryContext(ctx, `SELECT w.id, COALESCE(a.username,''), w.amount, w.method,
 w.account_info, w.realname, w.status, w.remark, w.created_at
FROM withdraw w LEFT JOIN account a ON a.id = w.account_id
WHERE `+cond+" ORDER BY w.id DESC LIMIT ? OFFSET ?", args...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询提现失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]AdminWithdrawRow, 0, limit)
	for rows.Next() {
		var w AdminWithdrawRow
		var created time.Time
		if err := rows.Scan(&w.ID, &w.Username, &w.Amount, &w.Method, &w.AccountInfo,
			&w.Realname, &w.Status, &w.Remark, &created); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描提现失败: %w", err)
		}
		w.CreatedAt = created.Format(time.DateTime)
		out = append(out, w)
	}
	return out, total, rows.Err()
}
