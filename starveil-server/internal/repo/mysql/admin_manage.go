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

// ErrForceSettleRejected 表示订单当前状态不允许特批补发。
var ErrForceSettleRejected = errors.New("mysql: 订单状态不允许特批补发")

// forceSettleResult 是特批补发写进 payment_log 的 result 值。
//
// 与回调（accept:... / reject:...）、后台手工标记（admin:manual）、退款（refund:*）
// 分开：巡检与对账按这个前缀就能把"人工放行的迟到到账"单独捞出来复核。
const forceSettleResult = "admin:force-settle"

// forceSettleOrderSQL 锁住订单，取出补发需要的字段。
const forceSettleOrderSQL = "SELECT account_id, group_id, status, days, plan, amount_cents" +
	" FROM `order` WHERE order_no = ? FOR UPDATE"

// forceSettleSQL 把 closed/failed 直接推到 paid。
//
// 条件里再写一次状态：并发的关单/退款可能刚改过它，0 行更新就是那个竞争，
// 由调用方回 ErrForceSettleRejected，而不是静默当成"补发成功"。
const forceSettleSQL = "UPDATE `order` SET status='paid', paid_at=?," +
	" notified_at=COALESCE(notified_at, ?), trade_no=?" +
	" WHERE order_no = ? AND status IN ('closed','failed')"

// ForceSettleClosed 特批补发：把「已关闭/失败、但平台确实收到钱」的订单补成已支付并发放权益。
//
// 为什么需要它：CloseExpiredOrders 在 30 分钟后关单，平台回调再晚到就被 settleSkip
// 当终态拒掉——拒绝本身是对的（迟到回调不能自动补发，那会给已退款单再发一次），
// 但日对账只能把它记成 missing_paid 然后永远挂着，运营没有任何处置入口。
// 这里就是那个入口：人工核对平台账单后点一次，走与回调完全相同的发放路径。
//
// 只允许 closed/failed：pending 可能正有回调在跑（两边同时发会重复发权益），
// paid 已经发过，refunded 已经退过。判断在行锁内做，与关单/退款并发时不会互相覆盖。
func (r *AdminOpsRepo) ForceSettleClosed(
	ctx context.Context, orderNo, tradeNo, operator string, now time.Time,
) (bool, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		accountID     int64
		groupID, days int
		cents         int64
		status, plan  string
	)
	err = tx.QueryRowContext(ctx, forceSettleOrderSQL, orderNo).Scan(
		&accountID, &groupID, &status, &days, &plan, &cents)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("mysql: 查询补发订单失败: %w", err)
	}
	if status != "closed" && status != "failed" {
		return false, fmt.Errorf("订单 %s 当前状态为 %s: %w", orderNo, status, ErrForceSettleRejected)
	}
	res, err := tx.ExecContext(ctx, forceSettleSQL, now, now, nullIfEmpty(tradeNo), orderNo)
	if err != nil {
		if isDuplicateKey(err) {
			return false, fmt.Errorf("mysql: 交易号 %q 已被其它订单占用: %w", tradeNo, ErrTradeNoReused)
		}
		return false, fmt.Errorf("mysql: 标记特批补发失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return false, fmt.Errorf("订单 %s 已被并发处理: %w", orderNo, ErrForceSettleRejected)
	}
	// 发放与回调走同一段代码（grantWindowTx）：grant_from/grant_to 一起算出来，
	// 补发的单也能按区间退款，不会落成一张没有区间的"老单"。
	from, to, err := grantWindowTx(ctx, tx, Membership{
		AccountID: accountID, GroupID: groupID, Days: payment.MemberDays(days, plan),
	}, now)
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, markGrantedSQL, now, from, to, orderNo); err != nil {
		return false, fmt.Errorf("mysql: 记录权益发放失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("mysql: 提交特批补发失败: %w", err)
	}
	// 审计放在提交之后：回滚掉的事务不该留下一条"已补发"的日志。
	NewAccountRepo(r.db).LogCallback(ctx, orderNo, tradeNo,
		fmt.Sprintf(`{"by":%q}`, operator), true, false, cents, forceSettleResult)
	return true, nil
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
//
// 换到付费组（group_id > 0）时，如果用户到期时间为空或已过期，**同时补一个兜底期**：
// IsVIP 判的是「group_id > 0 且 expires_at > now」，只改组不写到期时间，会出现
// "后台看起来已改成 VIP、客户端实际还是普通用户"——这是最典型的对不上。
//
// 兜底 30 天而不是组上的月数：account_group 已经没有价格/时长语义（那些迁到了
// member_plan），这里只是保证人工改组不漏写；精确时长应该走正式发放
// （支付回调 / 积分兑换 / 卡密），那些路径都会按套餐 days 落到 grant 区间里。
func (r *AdminOpsRepo) AdminUpdateUser(
	ctx context.Context, id int64, groupID int, status string, now time.Time,
) error {
	if _, err := r.db.db.ExecContext(ctx, `UPDATE account SET group_id = ?, status = ?,
 expires_at = CASE WHEN ? > 0 AND (expires_at IS NULL OR expires_at <= ?)
   THEN DATE_ADD(?, INTERVAL 30 DAY) ELSE expires_at END
 WHERE id = ?`, groupID, status, groupID, now, now, id); err != nil {
		return fmt.Errorf("mysql: 更新用户失败: %w", err)
	}
	return nil
}
