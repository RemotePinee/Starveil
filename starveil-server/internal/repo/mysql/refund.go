package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/payment"
)

// 退款仓库：退款单读写、权益回退、后台列表。
//
// 三条不变量写在这里，改这个文件的人必须守住：
//  1. 一张订单最多一张退款单（uk_order_no）——重复退款既可能重复扣权益，
//     也可能把已经退过的钱再退一次；
//  2. 只有 order.status='paid' 的订单能被确认为已退款；
//  3. 权益回退与「订单置 refunded + 退款单置 success」必须在同一个事务里：
//     分开提交时后一步失败就是"钱退了、会员还在"，或者反过来
//     "会员扣了、订单还是 paid"，后者会被对账当成该收的钱。

// ErrRefundExists 表示这张订单已经有退款单（uk_order_no 冲突）。
//
// 错误里带哨兵而不是裸 SQL 错误：service 要据此回"该订单已退过款"，
// 而不是把 "Duplicate entry 'SF...' for key" 弹给运营。
var ErrRefundExists = errors.New("mysql: 该订单已经有退款单")

// 退款单状态。requested 只是建单，真正的推进靠平台回包或人工确认。
const (
	RefundRequested  = "requested"
	RefundProcessing = "processing"
	RefundSuccess    = "success"
	RefundFailed     = "failed"
)

// RefundOrder 是退款决策需要的订单快照。
//
// Granted 单独取出来而不是留一个 NullTime：调用方只关心"发过没发过"，具体发放
// 时刻对回退逻辑没有意义。GrantFrom / GrantTo 是这单结算时落库的发放区间
// （迁移 0055），老单为空，退款走"减天数"的旧口径。
type RefundOrder struct {
	OrderNo     string
	AccountID   int64
	AmountCents int64
	Status      string
	Plan        string
	Days        int
	GroupID     int
	Granted     bool
	GrantFrom   sql.NullTime
	GrantTo     sql.NullTime
}

// RefundRow 是一行退款单。后台列表与详情共用，字段直接带 json tag。
//
// AmountCents 是整数分：后台对账要的是可比较的精确值，
// 用 float 展示金额迟早会在 x.xx5 这类边界上和订单对不上。
type RefundRow struct {
	ID          int64  `json:"id"`
	OrderNo     string `json:"order_no"`
	RefundNo    string `json:"refund_no"`
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
	Status      string `json:"status"`
	Operator    string `json:"operator"`
	PlatformMsg string `json:"platform_msg"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
	// Username 是下单账号，列表里方便运营确认"退给谁"。订单不存在时为空串。
	Username string `json:"username"`
}

// RefundOutcome 是一次「确认退款」的结果，供 service 写审计与拼回包。
type RefundOutcome struct {
	OrderNo     string
	RefundNo    string
	AmountCents int64
	Status      string
	// Revoked 表示本次真的扣回了会员天数。
	Revoked bool
	// Days 是扣回的天数（未扣回时为 0）。
	Days int
	// Already 表示确认前就已经是 success：重复确认是幂等的，不算失败。
	Already bool
}

// RefundOrder 按单号取退款决策所需的订单字段。
func (r *AccountRepo) RefundOrder(ctx context.Context, orderNo string) (RefundOrder, error) {
	var o RefundOrder
	var granted int
	err := r.db.db.QueryRowContext(ctx, refundOrderSQL, orderNo).Scan(&o.OrderNo, &o.AccountID,
		&o.AmountCents, &o.Status, &o.Plan, &o.Days, &o.GroupID, &granted,
		&o.GrantFrom, &o.GrantTo)
	if errors.Is(err, sql.ErrNoRows) {
		return RefundOrder{}, ErrNotFound
	}
	if err != nil {
		return RefundOrder{}, fmt.Errorf("mysql: 查询退款订单失败: %w", err)
	}
	o.Granted = granted != 0
	return o, nil
}

const refundOrderSQL = "SELECT order_no, account_id, amount_cents, status, plan, days, group_id," +
	" (granted_at IS NOT NULL), grant_from, grant_to FROM `order` WHERE order_no = ?"

const (
	// refundSelectBase 是列表与单条共用的投影。
	// 用户名走 order → account 两跳 LEFT JOIN：退款单本身不存账号，
	// 而运营看列表第一眼要确认"退给谁"。
	refundSelectBase = "SELECT r.id, r.order_no, r.refund_no, r.amount_cents, r.reason, r.status," +
		" r.operator, r.platform_msg, r.created_at, r.updated_at, COALESCE(a.username, '')" +
		" FROM refund r" +
		" LEFT JOIN `order` o ON o.order_no = r.order_no" +
		" LEFT JOIN account a ON a.id = o.account_id"
	refundByNoSQL    = refundSelectBase + " WHERE r.refund_no = ?"
	refundByOrderSQL = refundSelectBase + " WHERE r.order_no = ?"
)

// scanRefund 把一行投影读成 RefundRow。
func scanRefund(rows *sql.Rows) (RefundRow, error) {
	var v RefundRow
	var created, updated interface{ Format(string) string }
	if err := rows.Scan(&v.ID, &v.OrderNo, &v.RefundNo, &v.AmountCents, &v.Reason, &v.Status,
		&v.Operator, &v.PlatformMsg, &created, &updated, &v.Username); err != nil {
		return RefundRow{}, err
	}
	v.CreatedAt = created.Format("2006-01-02 15:04")
	v.UpdatedAt = updated.Format("2006-01-02 15:04")
	return v, nil
}

// RefundByNo 按退款单号取一条。
func (r *AccountRepo) RefundByNo(ctx context.Context, refundNo string) (RefundRow, error) {
	rows, err := r.db.db.QueryContext(ctx, refundByNoSQL, refundNo)
	if err != nil {
		return RefundRow{}, fmt.Errorf("mysql: 查询退款单失败: %w", err)
	}
	list, err := scanRows(rows, scanRefund)
	if err != nil {
		return RefundRow{}, fmt.Errorf("mysql: 扫描退款单失败: %w", err)
	}
	if len(list) == 0 {
		return RefundRow{}, ErrNotFound
	}
	return list[0], nil
}

// RefundByOrderNo 按订单号取退款单（重复退款的友好报错用）。
func (r *AccountRepo) RefundByOrderNo(ctx context.Context, orderNo string) (RefundRow, error) {
	rows, err := r.db.db.QueryContext(ctx, refundByOrderSQL, orderNo)
	if err != nil {
		return RefundRow{}, fmt.Errorf("mysql: 查询退款单失败: %w", err)
	}
	list, err := scanRows(rows, scanRefund)
	if err != nil {
		return RefundRow{}, fmt.Errorf("mysql: 扫描退款单失败: %w", err)
	}
	if len(list) == 0 {
		return RefundRow{}, ErrNotFound
	}
	return list[0], nil
}

const insertRefundSQL = "INSERT INTO refund (order_no, refund_no, amount_cents, reason, status," +
	" operator, platform_msg) VALUES (?,?,?,?,?,?,?)"

// CreateRefund 建退款单。
//
// 并发下两张请求会同时通过 service 的预检查，真正兜底的是 uk_order_no：
// 唯一键冲突翻译成 ErrRefundExists，而不是让调用方解析 SQL 错误文本。
func (r *AccountRepo) CreateRefund(ctx context.Context, in RefundRow) (int64, error) {
	res, err := r.db.db.ExecContext(ctx, insertRefundSQL, in.OrderNo, in.RefundNo,
		in.AmountCents, in.Reason, in.Status, in.Operator, in.PlatformMsg)
	if err != nil {
		if isDuplicateKey(err) {
			return 0, fmt.Errorf("mysql: 建退款单失败: %w", ErrRefundExists)
		}
		return 0, fmt.Errorf("mysql: 建退款单失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取退款单 id 失败: %w", err)
	}
	return id, nil
}

const setRefundStateSQL = "UPDATE refund SET status = ?, platform_msg = ?, updated_at = ?" +
	" WHERE refund_no = ? AND status <> 'success'"

// SetRefundState 推进退款单状态（processing / failed）。
//
// `status <> 'success'` 是关键：平台那边的"失败"回包可能在人工确认成功之后才到，
// 不挡的话会把一张已经退完的单改回 failed，运营再看到又去退一次。
// 这里不校验 RowsAffected：MySQL 在"值没变"时返回 0，那是正常情况，
// 用它判失败会让幂等的状态重放报错。
func (r *AccountRepo) SetRefundState(ctx context.Context, refundNo, status, platformMsg string, now time.Time) error {
	if _, err := r.db.db.ExecContext(ctx, setRefundStateSQL, status, platformMsg, now, refundNo); err != nil {
		return fmt.Errorf("mysql: 更新退款单状态失败: %w", err)
	}
	return nil
}

// clampRefundLimit 限制后台单页条数：退款单量小，但也不能让缺省 20 被改成 10000。
func clampRefundLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 20
	}
	return limit
}

// ListRefunds 分页查退款单，status 为空表示全部。
func (r *AccountRepo) ListRefunds(
	ctx context.Context, status string, page, limit int,
) ([]RefundRow, int, error) {
	cond, args := "1=1", make([]any, 0, 3)
	if status != "" {
		cond, args = "r.status = ?", append(args, status)
	}
	var total int
	if err := r.db.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM refund r WHERE "+cond, args...).
		Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计退款单失败: %w", err)
	}
	// 分页参数在这里再夹一次：service 已经夹过，但绕过 service 的调用（脚本、
	// 未来的内部工具）不该能用一个 page=0 拿到负 OFFSET。
	limit = clampRefundLimit(limit)
	if page <= 0 {
		page = 1
	}
	args = append(args, limit, (page-1)*limit)
	rows, err := r.db.db.QueryContext(ctx, refundSelectBase+" WHERE "+cond+
		" ORDER BY r.id DESC LIMIT ? OFFSET ?", args...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询退款单失败: %w", err)
	}
	out, err := scanRows(rows, scanRefund)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 扫描退款单失败: %w", err)
	}
	return out, total, nil
}

// RefundRevoke 是回退权益需要的目标。
type RefundRevoke struct {
	AccountID int64
	Days      int
	Now       time.Time
	// GrantFrom 是本单的发放起算点（迁移 0055 之后才有）；LaterGrant 表示本单之后
	// 还叠着别的发放——那种情形不能退回 GrantFrom，见 RevokeMembershipTx。
	GrantFrom  sql.NullTime
	LaterGrant bool
}

// revokeExpiresSQL 把本单买来的天数从到期时间里扣回去，且不低于 now。
//
// 为什么要 GREATEST(..., now)：用户可能已经用掉了大半时长（买了 30 天、过了 25 天再退款），
// 直接减 30 天会把到期时间推到过去，account.expires_at 变成"负债"。
// clamp 到 now 表示"从今天起没有会员了"，与用户直觉一致，也避免后续续费要先把负数补回来。
const revokeExpiresSQL = "UPDATE account SET" +
	" expires_at = GREATEST(DATE_SUB(COALESCE(expires_at, ?), INTERVAL ? DAY), ?) WHERE id = ?"

// revokeGroupSQL 在减完已经过期时把会员组降回默认组。
//
// 单独一条语句而不是塞进上面那一条：MySQL 单表 UPDATE 的赋值是从左到右生效的，
// 把 group_id 的判断写在同一个 SET 里，读到的 expires_at 是已经减过一次的值，
// 结果会再减一遍天数——这种"看起来对、只在特定列顺序下错"的写法最难查。
// 这里先减时间、再判过期，判断读到的就是最终值，没有任何顺序依赖。
//
// 默认组取「注册后默认归入」的那个（is_default=1 且已上架），没有则降 0：
// 降 0 是"普通用户"，不是"无组"——客户端按 group_id 取权限位，0 等于没有任何会员权限。
const revokeGroupSQL = "UPDATE account SET group_id = COALESCE((SELECT id FROM account_group" +
	" WHERE is_default = 1 AND status = 'published' ORDER BY sort, id LIMIT 1), 0)" +
	" WHERE id = ? AND expires_at <= ?"

// RevokeMembershipTx 在调用方事务里回退一笔会员权益。
//
// 只对 granted_at IS NOT NULL 的订单调用（由 ConfirmRefund 保证）：没发过权益的单
// 退款只是"原路退回"，动账号会把用户原有的会员时长扣掉。
func RevokeMembershipTx(ctx context.Context, tx *sql.Tx, target RefundRevoke) error {
	if target.Days <= 0 {
		// 天数快照为 0 只会出现在脏单上，memberDays 的调用方已经兜过底；
		// 这里再挡一次，避免一条 0 天的 UPDATE 白跑。
		return nil
	}
	// 口径二选一，理由见 RefundRevoke.GrantFrom：本单有区间且后面没叠别的发放时
	// 退回起算点，其余情形只扣本单天数（回退到起算点会截掉后面那单买的时间）。
	if target.GrantFrom.Valid && !target.LaterGrant {
		if _, err := tx.ExecContext(ctx, revokeToGrantFromSQL,
			target.GrantFrom.Time, target.Now, target.AccountID); err != nil {
			return fmt.Errorf("mysql: 回退会员到起算点失败: %w", err)
		}
	} else if _, err := tx.ExecContext(ctx, revokeExpiresSQL, target.Now, target.Days,
		target.Now, target.AccountID); err != nil {
		return fmt.Errorf("mysql: 回退会员时长失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, revokeGroupSQL, target.AccountID, target.Now); err != nil {
		return fmt.Errorf("mysql: 回退会员组失败: %w", err)
	}
	return nil
}

// revokeToGrantFromSQL 把到期时间回退到本单的起算点（不低于 now）。区间是本单
// 独有的，"退回这次购买之前"就是 expires_at = grant_from；GREATEST 兜住"时间已经
// 被用掉"——回退成过去等于给账上写一笔负会员，下次续费得先补回来。
const revokeToGrantFromSQL = "UPDATE account SET expires_at = GREATEST(?, ?) WHERE id = ?"

// 事务内的两把行锁。抽成常量是为了让"先退款单、后订单"这个顺序可被测试断言：
// 顺序写死在函数体里时，谁改一下语句顺序都不会被发现，直到并发退款撞上死锁。
const (
	lockRefundSQL = "SELECT order_no, amount_cents, status FROM refund" +
		" WHERE refund_no = ? FOR UPDATE"
	lockRefundOrderSQL = "SELECT order_no, account_id, amount_cents, status, plan, days," +
		" group_id, (granted_at IS NOT NULL), grant_from, grant_to FROM `order` WHERE order_no = ? FOR UPDATE"
)

// ConfirmRefund 在一个事务里完成「退款单置 success + 订单置 refunded + 回退权益」。
//
// 三条写操作必须原子：任何一步单独提交都会留下可被对账脚本误判的中间态
// （钱退了但订单还是 paid 会被当成应收，会员没扣则等于白送）。
// 重复确认直接返回 Already=true：后台按钮点两次、网络重发都不该报错。
func (r *AccountRepo) ConfirmRefund(
	ctx context.Context, refundNo, operator string, now time.Time,
) (RefundOutcome, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return RefundOutcome{}, fmt.Errorf("mysql: 开启退款事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	out, err := confirmRefundLocked(ctx, tx, refundNo, operator, now)
	if err != nil {
		return RefundOutcome{}, err
	}
	if err := tx.Commit(); err != nil {
		return RefundOutcome{}, fmt.Errorf("mysql: 提交退款事务失败: %w", err)
	}
	return out, nil
}

// confirmRefundLocked 是 ConfirmRefund 的事务内实现。
//
// 锁顺序固定「先退款单、后订单」：所有退款写入都按这个顺序加锁，
// 两个并发的确认请求才不会互相等成死锁。
func confirmRefundLocked(
	ctx context.Context, tx *sql.Tx, refundNo, operator string, now time.Time,
) (RefundOutcome, error) {
	var orderNo, status string
	var amount int64
	err := tx.QueryRowContext(ctx, lockRefundSQL, refundNo).Scan(&orderNo, &amount, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return RefundOutcome{}, ErrNotFound
	}
	if err != nil {
		return RefundOutcome{}, fmt.Errorf("mysql: 锁定退款单失败: %w", err)
	}
	out := RefundOutcome{OrderNo: orderNo, RefundNo: refundNo, AmountCents: amount, Status: RefundSuccess}
	if status == RefundSuccess {
		out.Already = true
		return out, nil
	}
	order, err := lockOrderForRefundTx(ctx, tx, orderNo)
	if err != nil {
		return RefundOutcome{}, err
	}
	revoked, err := revokeOrderBenefitsTx(ctx, tx, order, now)
	if err != nil {
		return RefundOutcome{}, err
	}
	out.Revoked, out.Days = revoked, revokedDays(revoked, order)
	if err := markRefundedTx(ctx, tx, refundNo, orderNo, operator, now); err != nil {
		return RefundOutcome{}, err
	}
	return out, nil
}

// lockOrderForRefundTx 锁订单行并取出回退所需字段；订单必须仍是 paid。
func lockOrderForRefundTx(ctx context.Context, tx *sql.Tx, orderNo string) (RefundOrder, error) {
	var o RefundOrder
	var granted int
	err := tx.QueryRowContext(ctx, lockRefundOrderSQL, orderNo).Scan(
		&o.OrderNo, &o.AccountID, &o.AmountCents, &o.Status, &o.Plan, &o.Days,
		&o.GroupID, &granted, &o.GrantFrom, &o.GrantTo)
	if err != nil {
		return o, fmt.Errorf("mysql: 锁定退款订单失败: %w", err)
	}
	if o.Status != "paid" {
		// 终态（closed/failed/refunded）不该再被退款：要么钱没收到，要么已经退过。
		return o, fmt.Errorf("mysql: 订单 %s 状态为 %s，不能退款: %w", orderNo, o.Status, ErrNotFound)
	}
	o.Granted = granted != 0
	return o, nil
}

// revokeOrderBenefitsTx 只对发过权益的订单扣回天数。
//
// 天数口径与发放完全一致（payment.MemberDays）：发放按订单快照的 days，
// 回退也必须按同一份快照，否则老订单（days=0）会算出 0 天而漏扣。
func revokeOrderBenefitsTx(
	ctx context.Context, tx *sql.Tx, order RefundOrder, now time.Time,
) (bool, error) {
	if !order.Granted {
		return false, nil
	}
	days := payment.MemberDays(order.Days, order.Plan)
	later, err := hasLaterGrantTx(ctx, tx, order.AccountID, order.OrderNo, order.GrantTo)
	if err != nil {
		return false, err
	}
	if err := RevokeMembershipTx(ctx, tx, RefundRevoke{
		AccountID: order.AccountID, Days: days, Now: now,
		GrantFrom: order.GrantFrom, LaterGrant: later,
	}); err != nil {
		return false, err
	}
	return true, nil
}

// revokedDays 返回真正扣回的天数（没扣回时为 0），让审计里能写清扣了多少。
func revokedDays(revoked bool, order RefundOrder) int {
	if !revoked {
		return 0
	}
	return payment.MemberDays(order.Days, order.Plan)
}

const (
	markOrderRefundedSQL = "UPDATE `order` SET status = 'refunded' WHERE order_no = ? AND status = 'paid'"
	markRefundDoneSQL    = "UPDATE refund SET status = 'success', operator = ?, updated_at = ?" +
		" WHERE refund_no = ?"
)

// markRefundedTx 落终态：订单 refunded + 退款单 success。
func markRefundedTx(ctx context.Context, tx *sql.Tx, refundNo, orderNo, operator string, now time.Time) error {
	res, err := tx.ExecContext(ctx, markOrderRefundedSQL, orderNo)
	if err != nil {
		return fmt.Errorf("mysql: 标记订单已退款失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		// 订单在这一刻已经不是 paid（并发退款 / 后台改状态）：整笔回滚，
		// 让调用方看到"状态已变"，而不是记一条与订单不符的退款成功。
		return fmt.Errorf("mysql: 订单 %s 已不是已支付状态: %w", orderNo, ErrNotFound)
	}
	if _, err := tx.ExecContext(ctx, markRefundDoneSQL, operator, now, refundNo); err != nil {
		return fmt.Errorf("mysql: 标记退款单成功失败: %w", err)
	}
	return nil
}
