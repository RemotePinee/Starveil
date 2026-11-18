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

// 退款落账：把一张退款单推成 success 的唯一入口。
//
// 单独一个文件而不是塞回 refund.go：那边讲"建单 / 列表 / 推进状态"，这里只回答
// 一个问题——**这张单现在能不能被写成 success**。它决定会员天数会不会被扣回，
// 是整条退款链路上唯一能直接造成用户资损的一步，所以状态表与加锁顺序写在一起。
//
// 状态机（confirmGate 的逐条实现）：
//
//	当前状态   | 人工确认（后台按钮） | 平台回包确认 | 结果
//	-----------|----------------------|--------------|----------------------------------
//	requested  | 必须带平台流水号      | 允许         | success：订单 refunded + 回退权益
//	processing | 允许                 | 允许         | success
//	success    | 允许（幂等）          | 允许         | Already=true，不写任何数据
//	failed     | 拒绝                 | 拒绝         | ErrRefundNotConfirmable，不写任何数据
//
// failed 为什么连平台回包都拒绝：failed 的语义是"平台明确拒绝、钱一分没退"。
// 把它推成 success 会扣回会员天数而钱留在平台，用户资损 + 客诉，而且账面上
// 完全看不出来（订单是 refunded、退款单是 success）。
//
// requested 为什么人工确认必须带流水号：requested 只表示"单建好了"，平台可能
// 压根没收到请求。凭一句"我退了"就扣用户会员，等于把资损的口子开在运营的
// 手速上；流水号是那次核对留下的凭据。

// ErrRefundNotConfirmable 表示这张退款单当前状态不能落成 success。
//
// 哨兵而不是普通错误：service 要据此把文案原样回给运营（400），
// 不能落到 500 的"确认退款失败"上——那样运营只会反复点同一颗按钮。
var ErrRefundNotConfirmable = errors.New("mysql: 退款单当前状态不可确认")

// NotConfirmableError 带上是哪一步拦下的。
//
// 不用 fmt.Errorf("%w: 原因")：那会把哨兵的默认文案也拼进去，回给后台的句子
// 里出现两遍"退款单当前状态不可确认"。Unwrap 仍然指向哨兵，errors.Is 照常可用。
type NotConfirmableError struct{ Reason string }

// Error 实现 error。
func (e *NotConfirmableError) Error() string { return "mysql: " + e.Reason }

// Unwrap 让 errors.Is(err, ErrRefundNotConfirmable) 成立。
func (e *NotConfirmableError) Unwrap() error { return ErrRefundNotConfirmable }

const (
	// reasonRefundRejected 对应 failed：平台拒绝过，只能重新发起。
	reasonRefundRejected = "这张退款单是平台拒绝的，钱一分没退，请先重新发起"
	// reasonRefundUnchecked 对应 requested 且没带流水号：本地没有任何"钱退成功了"的凭据。
	reasonRefundUnchecked = "平台已受理但本地未落账，请先在商户后台核对流水再确认"
	// reasonRefundUnknownStatus 对应库里的脏状态：宁可拒绝，也不按"其余都能确认"放行。
	reasonRefundUnknownStatus = "退款单状态异常，请刷新列表后重试"
)

// confirmGate 判定这张单现在能不能落账；返回 nil 表示可以。
//
// 纯函数、不碰库也不碰时间：这条判断错一次就是资损，所有分支都要能被单测
// 一条条钉住，不能只靠"连真库跑一遍看看"。
func confirmGate(status string, byPlatform bool, platformTradeNo string) error {
	switch status {
	case RefundSuccess, RefundProcessing:
		// success 是幂等重放（调用方标 Already）；processing 是"平台没有退款接口、
		// 运营已在商户后台退完"，这两种都直接放行。
		return nil
	case RefundRequested:
		// 平台自己的成功回包就是凭据；人工确认则必须拿出核对过的流水号。
		if byPlatform || strings.TrimSpace(platformTradeNo) != "" {
			return nil
		}
		return &NotConfirmableError{Reason: reasonRefundUnchecked}
	case RefundFailed:
		return &NotConfirmableError{Reason: reasonRefundRejected}
	default:
		return &NotConfirmableError{Reason: reasonRefundUnknownStatus}
	}
}

// refundConfirmIn 是一次落账请求。
//
// 用结构体而不是位置参数：三个字符串（单号 / 操作人 / 流水号）挨在一起，
// 位置传反了编译不报错，而"操作人写进流水号"这种事要到对账时才会被发现。
type refundConfirmIn struct {
	RefundNo        string
	Operator        string
	PlatformTradeNo string
	// ByPlatform 表示这次落账由平台自己的成功回包触发，不需要人工流水号。
	ByPlatform bool
	Now        time.Time
}

// ConfirmRefund 人工确认：退款单置 success + 订单置 refunded + 回退权益。
//
// platformTradeNo 是运营在商户后台核对到的平台流水号；requested 单必须提供，
// 规则见文件头的状态表。
func (r *AccountRepo) ConfirmRefund(
	ctx context.Context, refundNo, operator, platformTradeNo string, now time.Time,
) (RefundOutcome, error) {
	return r.settleRefund(ctx, refundConfirmIn{
		RefundNo: refundNo, Operator: operator,
		PlatformTradeNo: platformTradeNo, Now: now,
	})
}

// SettleRefund 平台回包确认：平台自己回了成功，不需要人工流水号。
//
// 与 ConfirmRefund 共用同一个事务实现（区别只在 confirmGate 的 byPlatform）：
// 分开写两份"退款成功"的逻辑迟早会漏掉其中一个副作用（回退权益 / 订单状态），
// 而那正是最贵的错账。
func (r *AccountRepo) SettleRefund(
	ctx context.Context, refundNo, operator string, now time.Time,
) (RefundOutcome, error) {
	return r.settleRefund(ctx, refundConfirmIn{
		RefundNo: refundNo, Operator: operator, ByPlatform: true, Now: now,
	})
}

// settleRefund 在一个事务里完成「退款单置 success + 订单置 refunded + 回退权益」。
//
// 三条写操作必须原子：任何一步单独提交都会留下可被对账脚本误判的中间态
// （钱退了但订单还是 paid 会被当成应收，会员没扣则等于白送）。
// 重复确认直接返回 Already=true：后台按钮点两次、网络重发都不该报错。
func (r *AccountRepo) settleRefund(ctx context.Context, in refundConfirmIn) (RefundOutcome, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return RefundOutcome{}, fmt.Errorf("mysql: 开启退款事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	out, err := confirmRefundLocked(ctx, tx, in)
	if err != nil {
		return RefundOutcome{}, err
	}
	if err := tx.Commit(); err != nil {
		return RefundOutcome{}, fmt.Errorf("mysql: 提交退款事务失败: %w", err)
	}
	return out, nil
}

// confirmRefundLocked 是 settleRefund 的事务内实现。
//
// 锁顺序固定「先退款单、后订单」：所有退款写入都按这个顺序加锁，
// 两个并发的确认请求才不会互相等成死锁。
//
// 状态判定放在锁内、且在任何写操作之前：failed 的单在这里直接返回，
// 事务随即回滚，订单 / 账号 / 退款单一个字节都不会被改。
func confirmRefundLocked(
	ctx context.Context, tx *sql.Tx, in refundConfirmIn,
) (RefundOutcome, error) {
	var orderNo, status, prevMsg string
	var amount int64
	err := tx.QueryRowContext(ctx, lockRefundSQL, in.RefundNo).
		Scan(&orderNo, &amount, &status, &prevMsg)
	if errors.Is(err, sql.ErrNoRows) {
		return RefundOutcome{}, ErrNotFound
	}
	if err != nil {
		return RefundOutcome{}, fmt.Errorf("mysql: 锁定退款单失败: %w", err)
	}
	if status == RefundSuccess {
		return RefundOutcome{
			OrderNo: orderNo, RefundNo: in.RefundNo, AmountCents: amount,
			Status: RefundSuccess, Already: true,
		}, nil
	}
	if err := confirmGate(status, in.ByPlatform, in.PlatformTradeNo); err != nil {
		return RefundOutcome{}, err
	}
	order, err := lockOrderForRefundTx(ctx, tx, orderNo)
	if err != nil {
		return RefundOutcome{}, err
	}
	revoked, err := revokeOrderBenefitsTx(ctx, tx, order, in.Now)
	if err != nil {
		return RefundOutcome{}, err
	}
	if err := markRefundedTx(ctx, tx, in, orderNo, prevMsg); err != nil {
		return RefundOutcome{}, err
	}
	return RefundOutcome{
		OrderNo: orderNo, RefundNo: in.RefundNo, AmountCents: amount,
		Status: RefundSuccess, Revoked: revoked, Days: revokedDays(revoked, order),
	}, nil
}

// 事务内的两把行锁。抽成常量是为了让"先退款单、后订单"这个顺序可被测试断言：
// 顺序写死在函数体里时，谁改一下语句顺序都不会被发现，直到并发退款撞上死锁。
//
// 退款单这一条一并读出 platform_msg：落账时要把它改写或保留（见 refundDoneMsg），
// 锁外再查一次读到的可能是别的请求刚写进去的值。
const (
	lockRefundSQL = "SELECT order_no, amount_cents, status, platform_msg FROM refund" +
		" WHERE refund_no = ? FOR UPDATE"
	lockRefundOrderSQL = "SELECT order_no, account_id, amount_cents, status, plan, days," +
		" group_id, (granted_at IS NOT NULL), grant_from, grant_to FROM `order` WHERE order_no = ? FOR UPDATE"
)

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
	markRefundDoneSQL    = "UPDATE refund SET status = 'success', operator = ?, platform_msg = ?," +
		" updated_at = ? WHERE refund_no = ?"
)

// refundMsgMax 与 refund.platform_msg 的 VARCHAR(255) 对齐。
const refundMsgMax = 255

// refundDoneMsg 组装落账时写进退款单的平台信息。
//
// 为什么流水号先塞进 platform_msg 而不是加一列：refund 表加列要走迁移，而这个
// 字段本来就是"平台侧的凭据 / 原话"，流水号属于同一类信息。格式固定写成
// trade_no=<x>，将来真要独立成列，按这个前缀回填即可。
// 平台回包确认没有人工流水号，就把原来的平台原话留着——它解释了这张单
// 为什么在 processing 上停过。
func refundDoneMsg(tradeNo, prev string) string {
	tradeNo = strings.TrimSpace(tradeNo)
	if tradeNo == "" {
		return clipRefundMsg(prev)
	}
	return clipRefundMsg("trade_no=" + tradeNo)
}

// clipRefundMsg 按 rune 截断到 platform_msg 的长度上限。
//
// 按 rune 而不是 byte：列宽单位是字符，按字节切会把中文切成半个字，
// 严格模式下直接报 Data too long，或者写进一串乱码。
func clipRefundMsg(s string) string {
	runes := []rune(s)
	if len(runes) <= refundMsgMax {
		return s
	}
	return string(runes[:refundMsgMax])
}

// markRefundedTx 落终态：订单 refunded + 退款单 success（带平台流水号）。
func markRefundedTx(
	ctx context.Context, tx *sql.Tx, in refundConfirmIn, orderNo, prevMsg string,
) error {
	res, err := tx.ExecContext(ctx, markOrderRefundedSQL, orderNo)
	if err != nil {
		return fmt.Errorf("mysql: 标记订单已退款失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		// 订单在这一刻已经不是 paid（并发退款 / 后台改状态）：整笔回滚，
		// 让调用方看到"状态已变"，而不是记一条与订单不符的退款成功。
		return fmt.Errorf("mysql: 订单 %s 已不是已支付状态: %w", orderNo, ErrNotFound)
	}
	msg := refundDoneMsg(in.PlatformTradeNo, prevMsg)
	if _, err := tx.ExecContext(ctx, markRefundDoneSQL, in.Operator, msg, in.Now, in.RefundNo); err != nil {
		return fmt.Errorf("mysql: 标记退款单成功失败: %w", err)
	}
	return nil
}
