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
//
// Days 是下单时的套餐快照：回调要按它发权益，而不是按当前的 plan/套餐价重算。
// CreatedAt 只给主动查单用：回调按单号直达，不需要它挑"该查哪一批"。
type PayOrder struct {
	ID          int64
	OrderNo     string
	AccountID   int64
	AmountCents int64
	Payment     string
	Status      string
	Plan        string
	Days        int
	GroupID     int
	CreatedAt   time.Time
}

// OrderForSettle 是结算时锁住的订单字段。
type OrderForSettle struct {
	AccountID int64
	GroupID   int
	Status    string
	Days      int
	Granted   sql.NullTime
}

// Membership 是一次会员发放的目标。
//
// Days 是首选口径；Months 只为改版前没有天数快照的老单保留，
// 由 membershipDays 折算成 days（months*30），不再直接出现在 SQL 里。
type Membership struct {
	AccountID int64
	GroupID   int
	Months    int
	Days      int
	// KeepGroup 为真时只在账号还没有组（group_id = 0）时才写组：
	// 卡密核销的老口径是"已经在组里的账号不降级也不换组，续费只延长时间"，
	// 无条件覆盖会把 VIP 用户塞回普通组。
	KeepGroup bool
}

// OrderForPay 按单号与账号取订单（防跨用户重放：必须同时匹配 account_id）。
func (r *AccountRepo) OrderForPay(ctx context.Context, orderNo string, accountID int64) (PayOrder, error) {
	var o PayOrder
	err := r.db.db.QueryRowContext(ctx, `SELECT id, order_no, account_id, amount_cents, payment,
 status, plan, days, group_id, created_at FROM `+"`order`"+`
 WHERE order_no = ? AND account_id = ?`, orderNo, accountID).Scan(
		&o.ID, &o.OrderNo, &o.AccountID, &o.AmountCents, &o.Payment, &o.Status,
		&o.Plan, &o.Days, &o.GroupID, &o.CreatedAt)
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
	err := r.db.db.QueryRowContext(ctx, `SELECT id, order_no, account_id, amount_cents, payment,
 status, plan, days, group_id, created_at FROM `+"`order`"+` WHERE order_no = ?`, orderNo).Scan(
		&o.ID, &o.OrderNo, &o.AccountID, &o.AmountCents, &o.Payment, &o.Status,
		&o.Plan, &o.Days, &o.GroupID, &o.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return PayOrder{}, ErrNotFound
	}
	if err != nil {
		return PayOrder{}, fmt.Errorf("mysql: 查询订单失败: %w", err)
	}
	return o, nil
}

// pendingReconcileSQL 取"该主动查一次"的待支付订单。
//
// 三个时间条件都要，且前两个落在 idx_status_time(status, created_at) 上：
//   - created_at >= ?（下界，7 天前）：更早的单不再查。平台侧订单查询普遍只保留
//     7~90 天，超过一周还没回调的单几乎都是用户没付，继续每分钟查只是烧配额；
//   - created_at < ?（上界，2 分钟前）：刚下的单用户还在收银台，平台侧必然是未支付，
//     查了也只会拿到"未支付"，白打一次接口；
//   - last_checked_at（节流）：5 分钟内查过的单不再入选。这一条是纯过滤条件，
//     走不上索引也不要紧——前两个条件已经把候选集收窄到"当天该查的那几十张单"，
//     为它单开索引反而给每次查单后的回写加一份写放大。
//
// ORDER BY id 升序（= 创建时间升序），优先查最接近关单的那批：
// 30 分钟没回调的 pending 单会被 CloseExpiredOrders 关掉，关掉之后 settleSkip
// 按终态拒绝、再也补不回来。所以宁可先救快过期的单，也不做随机或最新优先——
// 最新优先会在平台通知延迟时把"暂时未支付"误判成"不用管"，等单老了却不再查。
const pendingReconcileSQL = `SELECT id, order_no, account_id, amount_cents, payment,
 status, plan, days, group_id, created_at FROM ` + "`order`" + `
 WHERE status = 'pending' AND created_at >= ? AND created_at < ?
 AND (last_checked_at IS NULL OR last_checked_at < ?)
 ORDER BY id LIMIT ?`

// reconcileThrottle 是同一张 pending 单两次主动查单之间的最小间隔。
//
// 5 分钟的依据：30 分钟没回调就关单（schedule 的 pendingOrderTTL），窗口内至少还能
// 查 6 次，足以兜住"回调晚到"；再密就是纯浪费——易支付按 IP/商户限频，把配额烧在
// 还开着收银台的正常订单上，真正的丢失单反而排到后面查不到。
// 也不能更疏：间隔接近关单窗口就只剩一两次机会，撞上平台侧抖动就再也没有确认的机会
// （关单后 settleSkip 按终态拒绝，补不回来）。
const reconcileThrottle = 5 * time.Minute

// PendingOrdersForReconcile 取出需要主动查单的待支付订单（回调丢失兜底）。
//
// 参数是时间窗的两端，都是"创建时间"：newerThan 是下界（比它更早的单不要），
// olderThan 是上界（比它更新的单不要）。调用方传 newerThan=now-7d、olderThan=now-2min。
//
// 节流的基准时间与 last_checked_at 的回写都由 repo 自己算，签名保持不变：
// 再加一个 now 参数会顺着 PaymentRepo 接口牵连 service 与所有 fake。
// 回写放在"选中这一批"时而不是"查完之后"——查单循环在 service 里（本次不改），
// 而"被选中"本身等价于"本轮要查它"；代价是查询失败的单也要等满 5 分钟，
// 这类失败会如实落在 payment_log 的 reconcile:query-failed 审计里，可查可追。
func (r *AccountRepo) PendingOrdersForReconcile(
	ctx context.Context, newerThan, olderThan time.Time, limit int,
) ([]PayOrder, error) {
	now := time.Now()
	rows, err := r.db.db.QueryContext(ctx, pendingReconcileSQL, newerThan, olderThan,
		now.Add(-reconcileThrottle), clampReconcileLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询待核对订单失败: %w", err)
	}
	out, err := scanRows(rows, func(rows *sql.Rows) (PayOrder, error) {
		var o PayOrder
		if err := rows.Scan(&o.ID, &o.OrderNo, &o.AccountID, &o.AmountCents, &o.Payment,
			&o.Status, &o.Plan, &o.Days, &o.GroupID, &o.CreatedAt); err != nil {
			return o, fmt.Errorf("mysql: 扫描待核对订单失败: %w", err)
		}
		return o, nil
	})
	if err != nil {
		return nil, err
	}
	ids := make([]int64, 0, len(out))
	for _, o := range out {
		ids = append(ids, o.ID)
	}
	if err := r.MarkOrdersChecked(ctx, ids, now); err != nil {
		return nil, err
	}
	return out, nil
}

// clampReconcileLimit 限制单批查单数量：查单是串行 HTTP，批量越大越容易拖过 tick 间隔。
func clampReconcileLimit(limit int) int {
	if limit <= 0 || limit > 50 {
		return 20
	}
	return limit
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
	ctx context.Context, orderNo, tradeNo string, days int, now time.Time,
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
		order: o, orderNo: orderNo, tradeNo: tradeNo, days: days, now: now,
	})
	if err != nil || !applied {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("mysql: 提交订单结算失败: %w", err)
	}
	return true, nil
}

// settleTask 是一次结算的全部上下文：锁住的订单行 + 回调带来的交易号、天数与时间。
type settleTask struct {
	order   OrderForSettle
	orderNo string
	tradeNo string
	days    int
	now     time.Time
}

// settleLockedTx 在已加锁的事务里标记支付、发放权益并记下发放区间；返回是否真的发了权益。
func settleLockedTx(ctx context.Context, tx *sql.Tx, t settleTask) (bool, error) {
	if settleSkip(t.order) {
		return false, nil
	}
	if t.order.Status == "pending" {
		if err := MarkOrderPaidTx(ctx, tx, t.orderNo, t.tradeNo, t.now); err != nil {
			return false, err
		}
	}
	from, to, err := grantWindowTx(ctx, tx, Membership{
		AccountID: t.order.AccountID, GroupID: t.order.GroupID, Days: t.days,
	}, t.now)
	if err != nil {
		return false, err
	}
	if _, err := tx.ExecContext(ctx, markGrantedSQL, t.now, from, to, t.orderNo); err != nil {
		return false, fmt.Errorf("mysql: 记录权益发放失败: %w", err)
	}
	return true, nil
}

// settleSkip 判断这笔单是否压根不该发放：已发过权益的重复回调，以及 closed/failed 终态，
// 都按"已处理"回复平台，避免它无限重试。
//
// closed 必须在这里被拒绝：超时关单之后平台仍可能补一条迟到回调（用户真的付了钱），
// 但订单已经不在 pending，MarkOrderPaidTx 的条件更新会失败、事务回滚。
// 与其让回调报错让平台重试到天亮，不如此处直接当终态处理并留 accept:duplicate 审计——
// 这类"付了钱但单已关"的账要人工对账，不能靠重试自动发权益（那会让已退款单被补发）。
func settleSkip(o OrderForSettle) bool {
	if o.Status == "paid" {
		return o.Granted.Valid
	}
	return o.Status != "pending"
}

// SettleUngranted 补偿「钱到账但权益没发」的单，返回本次补发成功的数量。
//
// 平台放弃重试的单不会自己好，只能靠调度器定期扫 status='paid' AND granted_at IS NULL。
// 天数口径与回调、后台手工标记共用 payment.MemberDays，不在这里另写一套推月逻辑。
func (r *AccountRepo) SettleUngranted(ctx context.Context, limit int, now time.Time) (int, error) {
	list, err := r.listUngranted(ctx, clampSettleLimit(limit))
	if err != nil {
		return 0, err
	}
	settled := 0
	for _, p := range list {
		applied, serr := r.SettleOrder(ctx, p.orderNo, "", payment.MemberDays(p.days, p.plan), now)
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
	days    int
}

// listUngranted 取出待补发的订单（走 idx_status_time 的 status 前缀）。
func (r *AccountRepo) listUngranted(ctx context.Context, limit int) ([]pendingSettle, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT order_no, plan, days FROM `+"`order`"+`
 WHERE status = 'paid' AND granted_at IS NULL ORDER BY id LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询待补发订单失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]pendingSettle, 0, limit)
	for rows.Next() {
		var p pendingSettle
		if err := rows.Scan(&p.orderNo, &p.plan, &p.days); err != nil {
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
	err := tx.QueryRowContext(ctx, `SELECT account_id, group_id, status, days, granted_at
FROM `+"`order`"+` WHERE order_no = ? FOR UPDATE`, orderNo).
		Scan(&o.AccountID, &o.GroupID, &o.Status, &o.Days, &o.Granted)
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

// markGrantedSQL 记下「这次发过了」与「发的是哪一段」。
//
// 条件里的 granted_at IS NULL 不能去掉：重复回调不该把区间改成第二次算出来的值
// （那时的起算点已经是发完之后的到期时间），否则退款会把用户的时间截短。
const markGrantedSQL = "UPDATE `order` SET granted_at = ?, grant_from = ?, grant_to = ?" +
	" WHERE order_no = ? AND granted_at IS NULL"

// grantBaseSQL 读出这次发放的起算点，并锁住账号行。
//
// GREATEST(COALESCE(expires_at, ?), ?) 与原实现同口径：没到期就从原到期时间续，
// 已经过期就从 now 起算。取起算点这一查**必须**带 FOR UPDATE：读到的可能是
// 另一笔结算刚写回的到期时间，只有行锁才能保证"读到"与"写下"之间没人插进来
// （否则两笔并发发放会互相覆盖，少发天数）。
const grantBaseSQL = "SELECT GREATEST(COALESCE(expires_at, ?), ?) FROM account WHERE id = ? FOR UPDATE"

// grantMembershipSQL 把到期时间写成算好的绝对时间。
//
// 旧版是一条 UPDATE 里同时算基数与加法（GREATEST(...) + INTERVAL ? DAY）：并发安全，
// 但算不出"这次发到哪一天"，而退款要按区间回退。落库的 grant_to 必须与账号上的
// expires_at 是**同一个值**——两条 SQL 各自算一遍迟早会差一个时区（DATETIME 无时区，
// Go 侧按进程时区加天），所以加法只在 addDays 里做一次，这里只负责写。
const grantMembershipSQL = "UPDATE account SET expires_at = ?, group_id = ? WHERE id = ?"

// grantMembershipKeepGroupSQL 是"不动已有组"的版本，给卡密核销用（见 Membership.KeepGroup）。
const grantMembershipKeepGroupSQL = "UPDATE account SET expires_at = ?, group_id = IF(group_id = 0, ?, group_id) WHERE id = ?"

// membershipDays 决定这次发放多少天。
//
// Days 为 0 时回退成 months*30（改版前的老订单）：那些单没有天数快照，
// 只能按 plan 字符串推月，一个月按 30 天是历史口径，不能改——改了会让
// 老单的续费天数与用户已看到的到期日对不上。
func membershipDays(m Membership) int {
	if m.Days > 0 {
		return m.Days
	}
	months := m.Months
	if months <= 0 {
		months = 1 // 既没天数也没月数的脏单：按 1 个月，避免零时长订单
	}
	return months * 30
}

// addDays 按自然日加天数，与 MySQL 的 INTERVAL ? DAY 同口径。
func addDays(from time.Time, days int) time.Time { return from.AddDate(0, 0, days) }

// grantWindowTx 在调用方事务里延长会员，并返回本次发放的区间 [起算点, 到期时间]。
//
// 区间由结算方写回订单（order.grant_from / grant_to），退款按它回退。
// 没有订单的发放（积分兑换会员）丢掉区间也不会错：那条链路里没有"退这一单"的概念。
func grantWindowTx(
	ctx context.Context, tx *sql.Tx, m Membership, now time.Time,
) (from time.Time, to time.Time, err error) {
	if err := tx.QueryRowContext(ctx, grantBaseSQL, now, now, m.AccountID).Scan(&from); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return from, to, fmt.Errorf("mysql: 账号 %d 不存在，无法发放会员: %w", m.AccountID, ErrNotFound)
		}
		return from, to, fmt.Errorf("mysql: 读取会员起算点失败: %w", err)
	}
	to = addDays(from, membershipDays(m))
	sqlText := grantMembershipSQL
	if m.KeepGroup {
		sqlText = grantMembershipKeepGroupSQL
	}
	if _, err := tx.ExecContext(ctx, sqlText, to, m.GroupID, m.AccountID); err != nil {
		return from, to, fmt.Errorf("mysql: 发放会员失败: %w", err)
	}
	return from, to, nil
}

// laterGrantSQL 判断这个账号在本单之后还有没有别的发放。
//
// 判据是 grant_from >= 本单的 grant_to：叠加发放时后一单的起算点正是前一单的
// 到期时间，所以相等也算"在后面"。只认 status='paid'——已退款的后一单时间
// 已经被回退过，它的区间不再占着账号的到期时间。
const laterGrantSQL = "SELECT COUNT(*) FROM `order`" +
	" WHERE account_id = ? AND order_no <> ? AND status = 'paid'" +
	" AND grant_from IS NOT NULL AND grant_from >= ?"

// hasLaterGrantTx 报告本单之后是否还叠着别的发放（同一账号买过多单）。
// 老订单没有区间（selfTo 为空），退款本来就该走减天数的旧口径。
func hasLaterGrantTx(
	ctx context.Context, tx *sql.Tx, accountID int64, orderNo string, selfTo sql.NullTime,
) (bool, error) {
	if !selfTo.Valid {
		return false, nil
	}
	var n int
	if err := tx.QueryRowContext(ctx, laterGrantSQL, accountID, orderNo, selfTo.Time).Scan(&n); err != nil {
		return false, fmt.Errorf("mysql: 查询后续发放失败: %w", err)
	}
	return n > 0, nil
}

// GrantMembershipTx 在调用方事务里原子延长会员到期时间。
//
// 签名不带区间：调用方（积分兑换、卡密核销）里只有卡密那边有订单，
// 而它本来就自己写订单，不需要这个函数回传。需要区间的结算走 grantWindowTx。
func GrantMembershipTx(ctx context.Context, tx *sql.Tx, m Membership, now time.Time) error {
	_, _, err := grantWindowTx(ctx, tx, m, now)
	return err
}
