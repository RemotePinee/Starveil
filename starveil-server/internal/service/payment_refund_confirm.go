package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 退款落账的两个入口：平台回包确认（settle）与人工确认（ConfirmRefund）。
//
// 拆成单独文件是因为 payment_refund.go 已经贴着 450 行上限，而这一段不该被压缩：
// 它决定钱和会员天数谁先动，任何一句顺序写错都是资损。

// ErrRefundSettleFailed 平台已受理，但本地落账（订单置退款 + 回退权益）失败。
//
// 单独一个哨兵：这时钱已经离开平台，唯一的出路是运营拿着退款单号去商户后台
// 核对流水后回来确认。回 500 会把单号一起吞掉（前端只剩一句"确认退款失败"），
// 而这张单此后停在 requested，前端连"确认"按钮都不给——等于没有入口。
var ErrRefundSettleFailed = errors.New("service: 平台已受理但本地落账失败")

// settleReason 把落账失败翻译成一句运营能照着做的提示。
//
// 状态机拒绝（NotConfirmableError）自带原因（"平台拒绝过" / "先去核对流水"），
// 其余是 SQL、连接这类底层故障，对外只留下一步动作，原文进日志。
func settleReason(err error) string {
	var notConfirmable *mysql.NotConfirmableError
	if errors.As(err, &notConfirmable) {
		return notConfirmable.Reason
	}
	return "平台已受理但本地未落账，请先到商户后台核对流水，再点确认"
}

// settle 平台回包落账：退款单 success + 订单 refunded + 回退权益（同一事务）。
//
// 失败时**带着退款单号返回**：平台说退了但本地没落上，运营必须能拿这个单号
// 去商户后台核对；返回空结果等于把这半截流程的入口一起丢掉。
// 状态写 requested 是事实而不是猜测：落账是一个事务，失败即回滚，库里这张单
// 一步都没往前走。
func (s *RefundService) settle(ctx context.Context, row mysql.RefundRow) (RefundResult, error) {
	out, err := s.repo.SettleRefund(ctx, row.RefundNo, row.Operator, s.now())
	if err != nil {
		// 平台说退了但本地没落上：这是必须人工核对的账，日志里留全。
		s.log(ctx, row.OrderNo, row.AmountCents, "refund:confirm-failed")
		reason := settleReason(err)
		return RefundResult{
			RefundNo: row.RefundNo, Status: mysql.RefundRequested, PlatformMsg: reason,
		}, fmt.Errorf("%w: %s", ErrRefundSettleFailed, reason)
	}
	s.log(ctx, out.OrderNo, out.AmountCents, "refund:success")
	return RefundResult{RefundNo: row.RefundNo, Status: mysql.RefundSuccess}, nil
}

// ConfirmRefund 人工确认退款已完成，随后回退权益。
//
// 标准版只能手动退，所以这个入口不是"备选方案"而是主路径之一；
// 重复确认是幂等的（返回 Already=true），后台点两次不会重复扣权益。
//
// platformTradeNo 是运营在商户后台核对到的平台流水号。requested 单必须带：
// 那个状态只说明"单建好了"，平台可能压根没收到请求，凭一句话扣用户会员
// 就是这个链路上最直接的资损口。
func (s *RefundService) ConfirmRefund(
	ctx context.Context, refundNo, operator, platformTradeNo string,
) (mysql.RefundOutcome, error) {
	refundNo = strings.TrimSpace(refundNo)
	if refundNo == "" {
		return mysql.RefundOutcome{}, invalidInput("service: 退款单号不能为空")
	}
	out, err := s.repo.ConfirmRefund(ctx, refundNo, operator, strings.TrimSpace(platformTradeNo), s.now())
	if errors.Is(err, mysql.ErrNotFound) {
		return mysql.RefundOutcome{}, s.notFoundReason(ctx, refundNo)
	}
	var notConfirmable *mysql.NotConfirmableError
	if errors.As(err, &notConfirmable) {
		// 这不是故障，是状态机拒绝：原因本身就是下一步操作指令
		// （先重新发起 / 先去商户后台核对流水），原样透给运营。
		return mysql.RefundOutcome{}, invalidInput("%s", notConfirmable.Reason)
	}
	if err != nil {
		return mysql.RefundOutcome{}, fmt.Errorf("service: 确认退款失败: %w", err)
	}
	if !out.Already {
		s.log(ctx, out.OrderNo, out.AmountCents, "refund:success")
	}
	return out, nil
}

// notFoundReason 把仓库的 ErrNotFound 拆成两句运营能看懂的提示。
//
// 仓库层的同一个哨兵对应两种完全不同的现场：单号打错了，或订单在确认前
// 被并发改成了别的状态（后台关单、另一笔退款先落账）。回一句笼统的
// "不存在"会让运营一直重试，而真正的原因其实需要他去查订单。
func (s *RefundService) notFoundReason(ctx context.Context, refundNo string) error {
	if _, err := s.repo.RefundByNo(ctx, refundNo); errors.Is(err, mysql.ErrNotFound) {
		return invalidInput("service: 退款单 %s 不存在", refundNo)
	}
	return invalidInput("service: 退款单 %s 的订单已不是已支付状态", refundNo)
}
