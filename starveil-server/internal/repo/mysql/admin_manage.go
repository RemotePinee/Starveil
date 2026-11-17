package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/payment"
)

// 后台管理视角的列表查询：片库、订单、提现、用户。

// AdminVodRow 是后台片库列表的一行。
type AdminVodRow struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	// Poster 给概览页「最近入库」用：那格是海报墙，没有封面就只剩一行字
	Poster    string  `json:"poster"`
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
	listSQL := `SELECT v.id, v.name, COALESCE(c.name,''), COALESCE(v.poster,''), v.remarks, v.year, v.area,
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
		if err := rows.Scan(&v.ID, &v.Name, &v.Category, &v.Poster, &v.Remarks, &v.Year, &v.Area,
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
	ID       int64   `json:"id"`
	OrderNo  string  `json:"order_no"`
	Username string  `json:"username"`
	Amount   float64 `json:"amount"`
	Payment  string  `json:"payment"`
	Status   string  `json:"status"`
	Plan     string  `json:"plan"`
	// 套餐快照：改价后历史单仍能看出当时买的是哪一档、多少天。
	// 改版前的老订单这两列是 0，前端按"未记录"展示，别当成错误。
	PlanID    int    `json:"plan_id"`
	Days      int    `json:"days"`
	CreatedAt string `json:"created_at"`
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
		"o.payment, o.status, o.plan, o.plan_id, o.days, o.created_at FROM `order` o "+
		"LEFT JOIN account a ON a.id = o.account_id "+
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
			&o.Plan, &o.PlanID, &o.Days, &created); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描订单失败: %w", err)
		}
		o.CreatedAt = created.Format("2006-01-02 15:04")
		out = append(out, o)
	}
	return out, total, rows.Err()
}

// AdminSetOrderStatus 后台改订单状态：paid 与回调走同一条结算路径。
//
// 只处理 pending 的订单。paid 会在同一事务里标记支付并发放权益（和支付回调共用
// SettleOrder，避免"后台点了已支付但会员没发"），closed 只是关单。
// 返回 applied=false 表示订单已经被处理过。
func (r *AdminOpsRepo) AdminSetOrderStatus(ctx context.Context, orderNo, status string, now time.Time) (bool, error) {
	if status == "closed" {
		res, err := r.db.db.ExecContext(ctx,
			"UPDATE `order` SET status = 'closed' WHERE order_no = ? AND status = 'pending'", orderNo)
		if err != nil {
			return false, fmt.Errorf("mysql: 改订单状态失败: %w", err)
		}
		n, _ := res.RowsAffected()
		return n == 1, nil
	}
	if status != "paid" {
		return false, fmt.Errorf("mysql: 非法订单状态 %q", status)
	}
	plan, days, cents, err := r.orderPlanCents(ctx, orderNo)
	if err != nil {
		return false, err
	}
	account := NewAccountRepo(r.db)
	applied, err := account.SettleOrder(ctx, orderNo, "", payment.MemberDays(days, plan), now)
	if err != nil {
		return false, err
	}
	if applied {
		// 手工标记支付也算一次收款：写审计，result 固定 admin:manual 便于与平台回调区分。
		account.LogCallback(ctx, orderNo, "", `{"by":"admin"}`, true, false, cents, "admin:manual")
	}
	return applied, nil
}

// orderPlanCents 读订单的套餐、天数与金额（分），供后台结算使用。
//
// days 是下单时的套餐快照；0 表示改版前的老订单，交给 payment.MemberDays 回退推月。
func (r *AdminOpsRepo) orderPlanCents(ctx context.Context, orderNo string) (string, int, int64, error) {
	var (
		plan  string
		days  int
		cents int64
	)
	err := r.db.db.QueryRowContext(ctx,
		"SELECT plan, days, amount_cents FROM `order` WHERE order_no = ?", orderNo).
		Scan(&plan, &days, &cents)
	if errors.Is(err, sql.ErrNoRows) {
		return "", 0, 0, ErrNotFound
	}
	if err != nil {
		return "", 0, 0, fmt.Errorf("mysql: 查询订单失败: %w", err)
	}
	return plan, days, cents, nil
}

// withdrawTransition 是提现审核状态机：动作 → {允许的当前状态, 目标状态}。
//
// 旧实现三个动作都只允许从 pending 出发，"已通过"的单永远到不了 paid。
// 写成函数而不是包级 map：状态机是常量逻辑，不需要可变全局。
func withdrawTransition(action string) (from, to string, ok bool) {
	switch action {
	case "approve":
		return "pending", "approved", true
	case "reject":
		return "pending", "rejected", true
	case "pay":
		return "approved", "paid", true
	default:
		return "", "", false
	}
}

// ErrWithdrawStateConflict 表示当前状态不允许该审核动作。
var ErrWithdrawStateConflict = errors.New("mysql: 提现状态不允许此操作")

// ReviewWithdraw 审核提现：通过/拒绝/已打款；拒绝时按申请时扣掉的积分退回。
func (r *AdminOpsRepo) ReviewWithdraw(ctx context.Context, id int64, action, remark string) error {
	from, to, ok := withdrawTransition(action)
	if !ok {
		return fmt.Errorf("mysql: 非法审核动作 %q", action)
	}
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// 条件更新就是状态机本身：WHERE status=? 让两个人同时点通过时只有一次算数。
	res, err := tx.ExecContext(ctx,
		"UPDATE withdraw SET status = ?, remark = ? WHERE id = ? AND status = ?",
		to, remark, id, from)
	if err != nil {
		return fmt.Errorf("mysql: 更新提现状态失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("mysql: 提现 %d 当前状态不允许 %s: %w", id, action, ErrWithdrawStateConflict)
	}
	if action == "reject" {
		if err := refundWithdraw(ctx, tx, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// refundWithdraw 拒绝提现时把申请时实际扣掉的积分退回，不看当前汇率。
//
// 流水 ref 写 withdraw.id：一笔提现只可能有一条退款流水（配合 uk_award 天然幂等）。
func refundWithdraw(ctx context.Context, tx *sql.Tx, withdrawID int64) error {
	var (
		accountID int64
		points    float64
	)
	if err := tx.QueryRowContext(ctx,
		"SELECT account_id, points FROM withdraw WHERE id = ? FOR UPDATE", withdrawID).
		Scan(&accountID, &points); err != nil {
		return fmt.Errorf("mysql: 读取提现积分失败: %w", err)
	}
	if _, err := addPointsTx(ctx, tx, pointsDelta{
		accountID: accountID, delta: points, reason: "withdraw_refund", ref: fmt.Sprintf("%d", withdrawID),
	}); err != nil {
		return err
	}
	return nil
}

// SettleUngranted 补偿「钱到账但权益没发」的订单（转发到账号仓库，走同一条结算路径）。
func (r *AdminOpsRepo) SettleUngranted(ctx context.Context, limit int, now time.Time) (int, error) {
	return NewAccountRepo(r.db).SettleUngranted(ctx, limit, now)
}

// CloseExpiredOrders 关闭超时未支付的订单（转发到账号仓库，与客户端下单同一实现）。
//
// 不在后台侧另写一条 UPDATE：关单条件（只动 pending、只动超时前）必须只有一份，
// 两边写法漂移会让"后台手工关单"和"定时关单"对同一张单给出不同结论。
func (r *AdminOpsRepo) CloseExpiredOrders(ctx context.Context, before time.Time, limit int) (int64, error) {
	return NewAccountRepo(r.db).CloseExpiredOrders(ctx, before, limit)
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
