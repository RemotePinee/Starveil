package mysql

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// 重开一张 failed 的退款单。
//
// 单独一个文件而不是塞进 refund.go：那段的主线是"建单 → 推进 → 落账"，
// 这里只处理一个边界——平台拒绝过一次之后，运营补足余额/调整限额要能再退一次。
// 这条边界以前不存在（撞 uk_order_no 就永远回"已退过款"），
// 结果是一张 failed 的单只能改库才能继续，所以值得单独写清不变量。

// ErrRefundNotFailed 表示这张订单的退款单已经不是 failed，重开无从谈起。
//
// 单独一个哨兵而不是复用 ErrNotFound：调用方要回给运营的是"状态已经变了，
// 刷新后重试"，而不是 500，也不该被误判成"单号打错了"。
var ErrRefundNotFailed = errors.New("mysql: 退款单已不是失败状态")

// reopenFailedRefundSQL 把上一轮失败的退款单原地重开。
//
// 为什么是 UPDATE 而不是 DELETE + INSERT：uk_order_no 保证一单一行，
// 删了重建会丢掉建单时间，对账时看不出这张单其实退过两次尝试。
// status='failed' 写在 WHERE 里是并发下的唯一护栏：两个人同时点"重新发起"，
// 只有第一个人能把单子从那一步推走，第二个人的 RowsAffected 必为 0。
//
// 金额与原因刻意不动：重开是"再试一次同一笔退款"，不是换一笔——
// 改金额等于绕过 service 的金额交叉校验，改原因则会让原始客诉理由消失。
const reopenFailedRefundSQL = "UPDATE refund SET refund_no = ?, status = 'requested', operator = ?," +
	" platform_msg = '', updated_at = ? WHERE order_no = ? AND status = 'failed'"

// ReopenFailedRefund 重开这张单 failed 的退款单，返回重开后的整行。
//
// 返回整行而不是只返回 error：调用方要拿新单号、金额、操作人继续驱动平台退款，
// 自己再查一次读到的是可能已被并发改过的状态，等于把刚做的判断作废。
//
// 这里可以校验 RowsAffected（与 SetRefundState 相反）：退款单号每次重新生成，
// 命中行的这一列必然变化，所以 RowsAffected=0 只可能是没命中 status='failed'。
func (r *AccountRepo) ReopenFailedRefund(
	ctx context.Context, orderNo, newRefundNo, operator string, now time.Time,
) (RefundRow, error) {
	res, err := r.db.db.ExecContext(ctx, reopenFailedRefundSQL, newRefundNo, operator, now, orderNo)
	if err != nil {
		return RefundRow{}, fmt.Errorf("mysql: 重开退款单失败: %w", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		// 状态在读完之后被别人推进了（并发确认、另一笔重开）。让调用方回落到"已退过款"。
		return RefundRow{}, fmt.Errorf("mysql: 订单 %s 的退款单已不是失败状态: %w", orderNo, ErrRefundNotFailed)
	}
	return r.RefundByOrderNo(ctx, orderNo)
}
