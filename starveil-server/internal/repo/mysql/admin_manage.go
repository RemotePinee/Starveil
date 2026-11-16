package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// 后台管理视角的列表查询：片库、订单、提现、用户。

// AdminVodRow 是后台片库列表的一行。
type AdminVodRow struct {
	ID        int     `json:"id"`
	Name      string  `json:"name"`
	Category  string  `json:"category"`
	Remarks   string  `json:"remarks"`
	Year      string  `json:"year"`
	Area      string  `json:"area"`
	Score     float64 `json:"score"`
	Hits      int     `json:"hits"`
	Episodes  int     `json:"episodes"`
	Status    string  `json:"status"`
	UpdatedAt string  `json:"updated_at"`
}

// AdminVodFilter 是片库筛选条件。
type AdminVodFilter struct {
	Keyword    string
	CategoryID int
	Status     string
	Page       int
	Limit      int
}

// AdminListVods 分页查片库。
func (r *AdminOpsRepo) AdminListVods(ctx context.Context, f AdminVodFilter) ([]AdminVodRow, int, error) {
	where := []string{"v.deleted_at IS NULL"}
	args := make([]any, 0, 6)
	if f.Keyword != "" {
		where = append(where, "v.name LIKE ?")
		args = append(args, "%"+f.Keyword+"%")
	}
	if f.CategoryID > 0 {
		where = append(where, "v.category_id = ?")
		args = append(args, f.CategoryID)
	}
	if f.Status != "" {
		where = append(where, "v.status = ?")
		args = append(args, f.Status)
	}
	cond := strings.Join(where, " AND ")

	var total int
	countSQL := "SELECT COUNT(*) FROM vod v WHERE " + cond
	if err := r.db.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计片库失败: %w", err)
	}

	//nolint:gosec // cond 由本函数按固定片段拼装，用户输入全部走参数
	listSQL := `SELECT v.id, v.name, COALESCE(c.name,''), v.remarks, v.year, v.area,
 v.score, v.hits, (SELECT COUNT(*) FROM vod_episode e WHERE e.vod_id = v.id),
 v.status, v.updated_at
FROM vod v LEFT JOIN category c ON c.id = v.category_id
WHERE ` + cond + " ORDER BY v.updated_at DESC, v.id DESC LIMIT ? OFFSET ?"
	args = append(args, f.Limit, (f.Page-1)*f.Limit)

	rows, err := r.db.db.QueryContext(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询片库失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out, err := scanAdminVods(rows, f.Limit)
	if err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// scanAdminVods 读取片库行（与查询分离，便于控制在行数阈值内）。
func scanAdminVods(rows *sql.Rows, limit int) ([]AdminVodRow, error) {
	out := make([]AdminVodRow, 0, limit)
	for rows.Next() {
		var v AdminVodRow
		var updated interface{ Format(string) string }
		if err := rows.Scan(&v.ID, &v.Name, &v.Category, &v.Remarks, &v.Year, &v.Area,
			&v.Score, &v.Hits, &v.Episodes, &v.Status, &updated); err != nil {
			return nil, fmt.Errorf("mysql: 扫描片库失败: %w", err)
		}
		v.UpdatedAt = updated.Format("2006-01-02 15:04")
		out = append(out, v)
	}
	return out, rows.Err()
}

// AdminOrderRow 是后台订单行（带用户名）。
type AdminOrderRow struct {
	ID        int64   `json:"id"`
	OrderNo   string  `json:"order_no"`
	Username  string  `json:"username"`
	Amount    float64 `json:"amount"`
	Payment   string  `json:"payment"`
	Status    string  `json:"status"`
	Plan      string  `json:"plan"`
	CreatedAt string  `json:"created_at"`
}

// AdminListOrders 分页查订单。
func (r *AdminOpsRepo) AdminListOrders(ctx context.Context, status string, page, limit int) ([]AdminOrderRow, int, error) {
	cond := "1=1"
	args := make([]any, 0, 3)
	if status != "" {
		cond = "o.status = ?"
		args = append(args, status)
	}
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM `order` o WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计订单失败: %w", err)
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := r.db.db.QueryContext(ctx, "SELECT o.id, o.order_no, COALESCE(a.username,''), o.amount, "+
		"o.payment, o.status, o.plan, o.created_at FROM `order` o LEFT JOIN account a ON a.id = o.account_id "+
		"WHERE "+cond+" ORDER BY o.id DESC LIMIT ? OFFSET ?", args...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询订单失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]AdminOrderRow, 0, limit)
	for rows.Next() {
		var o AdminOrderRow
		var created interface{ Format(string) string }
		if err := rows.Scan(&o.ID, &o.OrderNo, &o.Username, &o.Amount, &o.Payment, &o.Status,
			&o.Plan, &created); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描订单失败: %w", err)
		}
		o.CreatedAt = created.Format("2006-01-02 15:04")
		out = append(out, o)
	}
	return out, total, rows.Err()
}

// AdminSetOrderStatus 后台改订单状态：只处理 pending 的订单。
//
// 语义按「先到先得」：pending → paid 才写 paid_at，
// pending → closed 只是关单。已经 paid/closed 的订单不再覆盖，
// 返回 applied=false 让调用方提示「订单已处理」。
func (r *AdminOpsRepo) AdminSetOrderStatus(ctx context.Context, orderNo, status string, now time.Time) (bool, error) {
	res, err := r.db.db.ExecContext(ctx,
		"UPDATE `order` SET status = ?, paid_at = IF(? = 'paid', ?, paid_at) "+
			"WHERE order_no = ? AND status = 'pending'", status, status, now, orderNo)
	if err != nil {
		return false, fmt.Errorf("mysql: 改订单状态失败: %w", err)
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// ReviewWithdraw 审核提现：通过/拒绝/已打款；拒绝时退回积分。
func (r *AdminOpsRepo) ReviewWithdraw(ctx context.Context, id int64, action, remark string) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		accountID int64
		status    string
	)
	if err := tx.QueryRowContext(ctx,
		"SELECT account_id, status FROM withdraw WHERE id = ? FOR UPDATE", id).Scan(&accountID, &status); err != nil {
		return fmt.Errorf("mysql: 查询提现失败: %w", err)
	}
	if status != "pending" {
		return fmt.Errorf("mysql: 该申请已处理")
	}

	next := map[string]string{"approve": "approved", "reject": "rejected", "pay": "paid"}[action]
	if next == "" {
		return fmt.Errorf("mysql: 非法审核动作 %q", action)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE withdraw SET status = ?, remark = ? WHERE id = ?", next, remark, id); err != nil {
		return fmt.Errorf("mysql: 更新提现状态失败: %w", err)
	}
	if action == "reject" {
		if err := refundWithdraw(ctx, tx, accountID, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// refundWithdraw 拒绝提现时把积分退回账号。
func refundWithdraw(ctx context.Context, tx *sql.Tx, accountID, withdrawID int64) error {
	var amount float64
	if err := tx.QueryRowContext(ctx,
		"SELECT amount FROM withdraw WHERE id = ?", withdrawID).Scan(&amount); err != nil {
		return fmt.Errorf("mysql: 读取提现金额失败: %w", err)
	}
	var goldPerYuan float64
	if err := tx.QueryRowContext(ctx,
		"SELECT COALESCE(CAST(value AS DECIMAL(10,2)),10) FROM setting WHERE key_name='gold_per_yuan'").
		Scan(&goldPerYuan); err != nil {
		goldPerYuan = 10
	}
	if _, err := addPointsTx(ctx, tx, accountID, amount*goldPerYuan, "withdraw_refund", ""); err != nil {
		return err
	}
	return nil
}

// AdminUserRow 是后台用户行。
type AdminUserRow struct {
	ID        int64   `json:"id"`
	Username  string  `json:"username"`
	Nickname  string  `json:"nickname"`
	Phone     string  `json:"phone"`
	GroupID   int     `json:"group_id"`
	Points    float64 `json:"points"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"created_at"`
}

// AdminListUsers 按关键词分页查用户。
func (r *AdminOpsRepo) AdminListUsers(ctx context.Context, keyword string, page, limit int) ([]AdminUserRow, int, error) {
	cond := "deleted_at IS NULL"
	args := make([]any, 0, 3)
	if keyword != "" {
		cond += " AND (username LIKE ? OR phone LIKE ?)"
		args = append(args, "%"+keyword+"%", "%"+keyword+"%")
	}
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM account WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计用户失败: %w", err)
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := r.db.db.QueryContext(ctx, "SELECT id, username, nickname, phone, group_id, points, "+
		"status, created_at FROM account WHERE "+cond+" ORDER BY id DESC LIMIT ? OFFSET ?", args...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询用户失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]AdminUserRow, 0, limit)
	for rows.Next() {
		var u AdminUserRow
		var created interface{ Format(string) string }
		if err := rows.Scan(&u.ID, &u.Username, &u.Nickname, &u.Phone, &u.GroupID, &u.Points,
			&u.Status, &created); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描用户失败: %w", err)
		}
		u.CreatedAt = created.Format("2006-01-02")
		out = append(out, u)
	}
	return out, total, rows.Err()
}

// AdminUpdateUser 改用户组/状态。
func (r *AdminOpsRepo) AdminUpdateUser(ctx context.Context, id int64, groupID int, status string) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE account SET group_id = ?, status = ? WHERE id = ?", groupID, status, id); err != nil {
		return fmt.Errorf("mysql: 更新用户失败: %w", err)
	}
	return nil
}
