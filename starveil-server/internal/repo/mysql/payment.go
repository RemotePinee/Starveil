package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/payment"
)

// 支付仓库：下单查询、回调审计、幂等标记、会员发放、结算补偿。

// ErrTradeNoReused 表示同一个平台交易号被用在了两个订单上（uk_trade_no 冲突）。
var ErrTradeNoReused = errors.New("mysql: 交易号已被其它订单占用")

// PayOrder 是支付流程需要的订单字段。
type PayOrder struct {
	ID          int64
	OrderNo     string
	AccountID   int64
	AmountCents int64
	Payment     string
	Status      string
	Plan        string
	GroupID     int
}

// OrderForSettle 是结算时锁住的订单字段。
type OrderForSettle struct {
	AccountID int64
	GroupID   int
	Status    string
	Granted   sql.NullTime
}

// Membership 是一次会员发放的目标。
type Membership struct {
	AccountID int64
	GroupID   int
	Months    int
}

// OrderForPay 按单号与账号取订单（防跨用户重放：必须同时匹配 account_id）。
func (r *AccountRepo) OrderForPay(ctx context.Context, orderNo string, accountID int64) (PayOrder, error) {
	var o PayOrder
	err := r.db.db.QueryRowContext(ctx, `SELECT id, order_no, account_id, amount_cents, payment, status, plan, group_id
FROM `+"`order`"+` WHERE order_no = ? AND account_id = ?`, orderNo, accountID).Scan(
		&o.ID, &o.OrderNo, &o.AccountID, &o.AmountCents, &o.Payment, &o.Status, &o.Plan, &o.GroupID)
	if errors.Is(err, sql.ErrNoRows) {
		return PayOrder{}, ErrNotFound
	}
	if err != nil {
		return PayOrder{}, fmt.Errorf("mysql: 查询订单失败: %w", err)
	}
	return o, nil
}

// OrderAmount 按单号取金额（回调里没有账号，只能按单号查）。
func (r *AccountRepo) OrderAmount(ctx context.Context, orderNo string) (PayOrder, error) {
	var o PayOrder
	err := r.db.db.QueryRowContext(ctx, `SELECT id, order_no, account_id, amount_cents, payment, status, plan, group_id
FROM `+"`order`"+` WHERE order_no = ?`, orderNo).Scan(
		&o.ID, &o.OrderNo, &o.AccountID, &o.AmountCents, &o.Payment, &o.Status, &o.Plan, &o.GroupID)
	if errors.Is(err, sql.ErrNoRows) {
		return PayOrder{}, ErrNotFound
	}
	if err != nil {
		return PayOrder{}, fmt.Errorf("mysql: 查询订单失败: %w", err)
	}
	return o, nil
}

// LogCallback 写回调审计；失败不影响主流程（审计不能反过来阻挡收款）。
//
// payment_log 上有 uk_out_result(out_trade_no, result)：同一个订单的同一个结论只留一条，
// 平台反复重试同一份坏回调时不会无限膨胀。
func (r *AccountRepo) LogCallback(ctx context.Context, orderNo, tradeNo, raw string, verifyOK, queryOK bool, cents int64, result string) {
	_, _ = r.db.db.ExecContext(ctx, `INSERT IGNORE INTO payment_log
 (out_trade_no, trade_no, raw, verify_ok, query_ok, amount_cents, result) VALUES (?,?,?,?,?,?,?)`,
		orderNo, tradeNo, raw, verifyOK, queryOK, cents, result)
}

// SettleOrder 在一个事务里完成「标记已支付 → 发放权益 → 记 granted_at」。
//
// 旧实现是两次独立提交（MarkOrderPaid 提交后再 GrantMembership）：中间失败就是
// 钱收了会员没发，而平台重试会走 duplicate 分支直接回 success，权益永久丢失。
// 现在任一步失败整个事务回滚，订单仍是 pending，平台重试会重新走完整流程。
// 对 status='paid' 但 granted_at 为空的单（历史缺陷、进程崩溃）也会就地补发。
func (r *AccountRepo) SettleOrder(
	ctx context.Context, orderNo, tradeNo string, months int, now time.Time,
) (bool, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	o, err := lockOrderTx(ctx, tx, orderNo)
	if err != nil {
		return false, err
	}
	applied, err := settleLockedTx(ctx, tx, settleTask{
		order: o, orderNo: orderNo, tradeNo: tradeNo, months: months, now: now,
	})
	if err != nil || !applied {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("mysql: 提交订单结算失败: %w", err)
	}
	return true, nil
}

// settleTask 是一次结算的全部上下文：锁住的订单行 + 回调带来的交易号、月份与时间。
type settleTask struct {
	order   OrderForSettle
	orderNo string
	tradeNo string
	months  int
	now     time.Time
}

// settleLockedTx 在已加锁的事务里标记支付、发放权益并记 granted_at；返回是否真的发了权益。
func settleLockedTx(ctx context.Context, tx *sql.Tx, t settleTask) (bool, error) {
	if settleSkip(t.order) {
		return false, nil
	}
	if t.order.Status == "pending" {
		if err := MarkOrderPaidTx(ctx, tx, t.orderNo, t.tradeNo, t.now); err != nil {
			return false, err
		}
	}
	if err := GrantMembershipTx(ctx, tx, Membership{
		AccountID: t.order.AccountID, GroupID: t.order.GroupID, Months: t.months,
	}, t.now); err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE `order` SET granted_at = ? WHERE order_no = ? AND granted_at IS NULL", t.now, t.orderNo); err != nil {
		return false, fmt.Errorf("mysql: 记录权益发放失败: %w", err)
	}
	return true, nil
}

// settleSkip 判断这笔单是否压根不该发放：已发过权益的重复回调，以及 closed/failed 终态，
// 都按"已处理"回复平台，避免它无限重试。
func settleSkip(o OrderForSettle) bool {
	if o.Status == "paid" {
		return o.Granted.Valid
	}
	return o.Status != "pending"
}

// SettleUngranted 补偿「钱到账但权益没发」的单，返回本次补发成功的数量。
//
// 平台放弃重试的单不会自己好，只能靠调度器定期扫 status='paid' AND granted_at IS NULL。
func (r *AccountRepo) SettleUngranted(ctx context.Context, limit int, now time.Time) (int, error) {
	list, err := r.listUngranted(ctx, clampSettleLimit(limit))
	if err != nil {
		return 0, err
	}
	settled := 0
	for _, p := range list {
		applied, serr := r.SettleOrder(ctx, p.orderNo, "", payment.MonthsOf(p.plan), now)
		if serr != nil {
			return settled, fmt.Errorf("mysql: 补发订单 %s 失败: %w", p.orderNo, serr)
		}
		if applied {
			settled++
		}
	}
	return settled, nil
}

// pendingSettle 是一行待补发的订单。
type pendingSettle struct {
	orderNo string
	plan    string
}

// listUngranted 取出待补发的订单（走 idx_status_time 的 status 前缀）。
func (r *AccountRepo) listUngranted(ctx context.Context, limit int) ([]pendingSettle, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT order_no, plan FROM `+"`order`"+`
 WHERE status = 'paid' AND granted_at IS NULL ORDER BY id LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询待补发订单失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]pendingSettle, 0, limit)
	for rows.Next() {
		var p pendingSettle
		if err := rows.Scan(&p.orderNo, &p.plan); err != nil {
			return nil, fmt.Errorf("mysql: 扫描待补发订单失败: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// clampSettleLimit 限制单次补发的批量，避免长时间持锁。
func clampSettleLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 20
	}
	return limit
}

// lockOrderTx 锁订单行并返回结算需要的字段。
func lockOrderTx(ctx context.Context, tx *sql.Tx, orderNo string) (OrderForSettle, error) {
	var o OrderForSettle
	err := tx.QueryRowContext(ctx, `SELECT account_id, group_id, status, granted_at
FROM `+"`order`"+` WHERE order_no = ? FOR UPDATE`, orderNo).
		Scan(&o.AccountID, &o.GroupID, &o.Status, &o.Granted)
	if errors.Is(err, sql.ErrNoRows) {
		return o, ErrNotFound
	}
	if err != nil {
		return o, fmt.Errorf("mysql: 查询订单失败: %w", err)
	}
	return o, nil
}

// MarkOrderPaidTx 在调用方事务里做幂等的 pending → paid 迁移。
//
// 只有真正完成迁移才返回 nil：0 行更新说明订单已不是 pending，调用方必须回滚整个事务。
// trade_no 为空写 NULL：后台手工标记没有平台交易号，写空串会让多张手工单撞上
// uk_trade_no（唯一索引允许多个 NULL）。
func MarkOrderPaidTx(ctx context.Context, tx *sql.Tx, orderNo, tradeNo string, now time.Time) error {
	res, err := tx.ExecContext(ctx, "UPDATE `order` SET status='paid', trade_no=?, paid_at=?, "+
		"notified_at=COALESCE(notified_at, ?) WHERE order_no = ? AND status = 'pending'",
		nullIfEmpty(tradeNo), now, now, orderNo)
	if err != nil {
		if isDuplicateKey(err) {
			return fmt.Errorf("mysql: 交易号 %q 已被其它订单占用: %w", tradeNo, ErrTradeNoReused)
		}
		return fmt.Errorf("mysql: 标记订单已支付失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return fmt.Errorf("mysql: 订单 %s 已不是待支付状态: %w", orderNo, ErrNotFound)
	}
	return nil
}

// GrantMembershipTx 在调用方事务里原子延长会员到期时间。
//
// 单条 SQL 用 GREATEST(COALESCE(expires_at, now), now) 作为基数再加月数：
// 旧实现先 SELECT expires_at 再 UPDATE，两笔并发已付订单会互相覆盖，少发月份。
func GrantMembershipTx(ctx context.Context, tx *sql.Tx, m Membership, now time.Time) error {
	months := m.Months
	if months <= 0 {
		months = 1 // plan 为空时按 1 个月，避免零时长订单
	}
	// 到期时间必然前移，RowsAffected 恒为 1（账号不存在为 0），不在这里判定。
	if _, err := tx.ExecContext(ctx, `UPDATE account SET
 expires_at = DATE_ADD(GREATEST(COALESCE(expires_at, ?), ?), INTERVAL ? MONTH), group_id = ? WHERE id = ?`,
		now, now, months, m.GroupID, m.AccountID); err != nil {
		return fmt.Errorf("mysql: 发放会员失败: %w", err)
	}
	return nil
}
