package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// 交易域数据访问：订单、支付渠道、卡密、提现。

// OrderRow 是订单（后台与客户端共用）。
type OrderRow struct {
	ID        int64   `json:"id"`
	OrderNo   string  `json:"order_no"`
	AccountID int64   `json:"account_id"`
	Amount    float64 `json:"amount"`
	Payment   string  `json:"payment"`
	Status    string  `json:"status"`
	Plan      string  `json:"plan"`
	GroupID   int     `json:"group_id"`
	CreatedAt string  `json:"created_at"`
}

// CreateOrder 建单；order_no 由服务层生成，唯一键兜住并发重复。
func (r *AccountRepo) CreateOrder(ctx context.Context, o OrderRow) (int64, error) {
	// amount_cents 与 amount 同时写：回调比对只用整数分，避免浮点误差
	cents := int64(o.Amount*100 + 0.5)
	res, err := r.db.db.ExecContext(ctx, `INSERT INTO `+"`order`"+`
 (order_no, account_id, amount, amount_cents, payment, status, plan, group_id) VALUES (?,?,?,?,?,?,?,?)`,
		o.OrderNo, o.AccountID, o.Amount, cents, o.Payment, "pending", o.Plan, o.GroupID)
	if err != nil {
		return 0, fmt.Errorf("mysql: 建单失败: %w", err)
	}
	return res.LastInsertId()
}

// ListOrders 返回账号的订单（分页）。
func (r *AccountRepo) ListOrders(ctx context.Context, accountID int64, page, limit int) ([]OrderRow, int, error) {
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM `order` WHERE account_id = ?", accountID).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计订单失败: %w", err)
	}
	rows, err := r.db.db.QueryContext(ctx, "SELECT id, order_no, account_id, amount, payment, status, "+
		"plan, group_id, created_at FROM `order` WHERE account_id = ? ORDER BY id DESC LIMIT ? OFFSET ?",
		accountID, limit, (page-1)*limit)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询订单失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]OrderRow, 0, limit)
	for rows.Next() {
		var o OrderRow
		var created time.Time
		if err := rows.Scan(&o.ID, &o.OrderNo, &o.AccountID, &o.Amount, &o.Payment, &o.Status,
			&o.Plan, &o.GroupID, &created); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描订单失败: %w", err)
		}
		o.CreatedAt = created.Format(time.DateTime)
		out = append(out, o)
	}
	return out, total, rows.Err()
}

// OrderByNo 按单号取订单（回调与详情用）。
func (r *AccountRepo) OrderByNo(ctx context.Context, orderNo string, accountID int64) (OrderRow, error) {
	var o OrderRow
	var created time.Time
	err := r.db.db.QueryRowContext(ctx, "SELECT id, order_no, account_id, amount, payment, status, "+
		"plan, group_id, created_at FROM `order` WHERE order_no = ? AND account_id = ?", orderNo, accountID).Scan(
		&o.ID, &o.OrderNo, &o.AccountID, &o.Amount, &o.Payment, &o.Status, &o.Plan, &o.GroupID, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return OrderRow{}, ErrNotFound
	}
	if err != nil {
		return OrderRow{}, fmt.Errorf("mysql: 查询订单失败: %w", err)
	}
	o.CreatedAt = created.Format(time.DateTime)
	return o, nil
}

// PayChannels 返回启用的支付渠道。
//
//nolint:dupl // 与首页仓库的同名方法同形，合并会让依赖方向变乱
func (r *AccountRepo) PayChannels(ctx context.Context) ([]map[string]string, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT code, name FROM pay_channel WHERE status = 'published' ORDER BY sort, id")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询支付渠道失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]map[string]string, 0, 4)
	for rows.Next() {
		var code, name string
		if err := rows.Scan(&code, &name); err != nil {
			return nil, fmt.Errorf("mysql: 扫描支付渠道失败: %w", err)
		}
		out = append(out, map[string]string{"code": code, "name": name})
	}
	return out, rows.Err()
}

// RedeemCard 核销卡密：事务内锁定卡、标记已用、给账号加到期时间。
//
// 返回 (卡类型, 面值/天数, 新到期时间)。
func (r *AccountRepo) RedeemCard(ctx context.Context, accountID int64, cardNo, cardPwd string, now time.Time) (string, int, time.Time, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return "", 0, time.Time{}, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	id, kind, value, points, err := lockCard(ctx, tx, cardNo, cardPwd)
	if err != nil {
		return "", 0, time.Time{}, err
	}
	if kind == "points" {
		if err := redeemPointsCard(ctx, tx, accountID, id, cardNo, points, now); err != nil {
			return "", 0, time.Time{}, err
		}
		return kind, points, time.Time{}, nil
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE card SET status='used', used_by=?, used_at=? WHERE id=?", accountID, now, id); err != nil {
		return "", 0, time.Time{}, fmt.Errorf("mysql: 标记卡密失败: %w", err)
	}
	expires, err := extendAccount(ctx, tx, accountID, value, now)
	if err != nil {
		return "", 0, time.Time{}, err
	}
	if err := tx.Commit(); err != nil {
		return "", 0, time.Time{}, fmt.Errorf("mysql: 提交卡密核销失败: %w", err)
	}
	return kind, value, expires, nil
}

// lockCard 锁住卡密行并校验状态与口令。
func lockCard(ctx context.Context, tx *sql.Tx, cardNo, cardPwd string) (int64, string, int, int, error) {
	var (
		id       int64
		kind     string
		value    int
		money    float64
		points   int
		status   string
		sale     int
		storedPw string
	)
	err := tx.QueryRowContext(ctx, "SELECT id, card_type, card_value, card_money, card_points, "+
		"status, sale_status, card_pwd FROM card WHERE card_no = ? FOR UPDATE", cardNo).
		Scan(&id, &kind, &value, &money, &points, &status, &sale, &storedPw)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", 0, 0, ErrNotFound
	}
	if err != nil {
		return 0, "", 0, 0, fmt.Errorf("mysql: 查询卡密失败: %w", err)
	}
	if status != "unused" {
		return 0, "", 0, 0, fmt.Errorf("mysql: 卡密已被使用")
	}
	if storedPw != cardPwd {
		return 0, "", 0, 0, fmt.Errorf("mysql: 卡密口令错误")
	}
	if sale == 0 {
		return 0, "", 0, 0, fmt.Errorf("mysql: 卡密已停售")
	}
	// 金额卡按"元 → 积分"折算；点数卡直接发积分；会员卡按天数
	if money > 0 {
		points += int(money * 10)
		kind = "points"
	}
	return id, kind, value, points, nil
}

// extendAccount 延长会员到期时间，返回新的到期时间。
func extendAccount(ctx context.Context, tx *sql.Tx, accountID int64, days int, now time.Time) (time.Time, error) {
	var current sql.NullTime
	if err := tx.QueryRowContext(ctx,
		"SELECT expires_at FROM account WHERE id = ?", accountID).Scan(&current); err != nil {
		return time.Time{}, fmt.Errorf("mysql: 读取到期时间失败: %w", err)
	}
	expires := extendExpiry(now, current, days)
	if _, err := tx.ExecContext(ctx,
		"UPDATE account SET expires_at = ?, group_id = IF(group_id = 0, 1, group_id) WHERE id = ?",
		expires, accountID); err != nil {
		return time.Time{}, fmt.Errorf("mysql: 更新会员到期失败: %w", err)
	}
	return expires, nil
}

// extendExpiry 在"当前到期时间"与"现在"里取较晚者再加天数，
// 避免提前续费把剩余时长清零。
func extendExpiry(now time.Time, current sql.NullTime, days int) time.Time {
	base := now
	if current.Valid && current.Time.After(now) {
		base = current.Time
	}
	return base.AddDate(0, 0, days)
}

// CreateWithdraw 提交提现申请（扣积分在同事务内完成）。
func (r *AccountRepo) CreateWithdraw(ctx context.Context, w WithdrawRow) (int64, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := addPointsTx(ctx, tx, w.AccountID, -w.Points, "withdraw", ""); err != nil {
		return 0, err
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO withdraw
 (account_id, amount, method, account_info, realname, qrcode, status) VALUES (?,?,?,?,?,?, 'pending')`,
		w.AccountID, w.Amount, w.Method, w.AccountInfo, w.Realname, w.Qrcode)
	if err != nil {
		return 0, fmt.Errorf("mysql: 提交提现失败: %w", err)
	}
	id, _ := res.LastInsertId()
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("mysql: 提交提现事务失败: %w", err)
	}
	return id, nil
}

// WithdrawRow 是提现记录。
type WithdrawRow struct {
	ID          int64   `json:"id"`
	AccountID   int64   `json:"account_id"`
	Amount      float64 `json:"amount"`
	Points      float64 `json:"-"`
	Method      string  `json:"method"`
	AccountInfo string  `json:"account_info"`
	Realname    string  `json:"realname"`
	Qrcode      string  `json:"qrcode"`
	Status      string  `json:"status"`
	CreatedAt   string  `json:"created_at"`
}

// ListWithdraws 返回账号的提现记录。
func (r *AccountRepo) ListWithdraws(ctx context.Context, accountID int64, limit int) ([]WithdrawRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, account_id, amount, method, account_info,
 realname, qrcode, status, created_at FROM withdraw WHERE account_id = ? ORDER BY id DESC LIMIT ?`,
		accountID, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询提现失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]WithdrawRow, 0, limit)
	for rows.Next() {
		var w WithdrawRow
		var created time.Time
		if err := rows.Scan(&w.ID, &w.AccountID, &w.Amount, &w.Method, &w.AccountInfo,
			&w.Realname, &w.Qrcode, &w.Status, &created); err != nil {
			return nil, fmt.Errorf("mysql: 扫描提现失败: %w", err)
		}
		w.CreatedAt = created.Format(time.DateTime)
		out = append(out, w)
	}
	return out, rows.Err()
}

// redeemPointsCard 核销积分卡：加积分 + 标记卡密已用，同一事务。
func redeemPointsCard(
	ctx context.Context, tx *sql.Tx, accountID, cardID int64, cardNo string, points int, now time.Time,
) error {
	if _, err := addPointsTx(ctx, tx, accountID, float64(points), "card", cardNo); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE card SET status='used', used_by=?, used_at=? WHERE id=?", accountID, now, cardID); err != nil {
		return fmt.Errorf("mysql: 标记卡密失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("mysql: 提交卡密核销失败: %w", err)
	}
	return nil
}
