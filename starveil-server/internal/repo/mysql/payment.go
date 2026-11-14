package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// 支付仓库：下单查询、回调审计、幂等标记、会员发放。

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
func (r *AccountRepo) LogCallback(ctx context.Context, orderNo, tradeNo, raw string, verifyOK, queryOK bool, cents int64, result string) {
	_, _ = r.db.db.ExecContext(ctx, `INSERT INTO payment_log
 (out_trade_no, trade_no, raw, verify_ok, query_ok, amount_cents, result) VALUES (?,?,?,?,?,?,?)`,
		orderNo, tradeNo, raw, verifyOK, queryOK, cents, result)
}

// MarkOrderPaid 幂等标记已支付：只有 pending → paid 的这次更新算数。
//
// 返回 applied=true 表示本次调用完成了状态迁移，调用方才能发放权益；
// 重复回调会拿到 applied=false，直接回 success，不再加一次会员。
func (r *AccountRepo) MarkOrderPaid(ctx context.Context, orderNo, tradeNo string, now time.Time) (bool, error) {
	res, err := r.db.db.ExecContext(ctx, "UPDATE `order` SET status='paid', trade_no=?, paid_at=?, notified_at=COALESCE(notified_at, ?) "+
		"WHERE order_no = ? AND status = 'pending'", tradeNo, now, now, orderNo)
	if err != nil {
		return false, fmt.Errorf("mysql: 标记订单已支付失败: %w", err)
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// GrantMembership 按订单发放会员时长（与标记支付同事务由调用方控制）。
//
// 这里按 plan 的月数延长；plan 为空时按 1 个月，避免零时长订单。
func (r *AccountRepo) GrantMembership(ctx context.Context, accountID int64, groupID, months int, now time.Time) error {
	if months <= 0 {
		months = 1
	}
	var current sql.NullTime
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT expires_at FROM account WHERE id = ?", accountID).Scan(&current); err != nil {
		return fmt.Errorf("mysql: 读取到期时间失败: %w", err)
	}
	base := now
	if current.Valid && current.Time.After(now) {
		base = current.Time
	}
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE account SET expires_at = ?, group_id = ? WHERE id = ?",
		base.AddDate(0, months, 0), groupID, accountID); err != nil {
		return fmt.Errorf("mysql: 发放会员失败: %w", err)
	}
	return nil
}
