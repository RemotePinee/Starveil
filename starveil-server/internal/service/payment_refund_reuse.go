package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 退款前的护栏，以及"上一轮失败的退款单还能不能继续用"。
//
// 拆在这里是为了让 payment_refund.go 只剩主干（校验 → 建单/重开 → 驱动平台 → 落账）。
// 本文件里的两个判断都是"错一次就退错钱"的地方，单独成文件方便逐条对着注释 review：
//   - crossCheckAmount：平台到底有没有收到过这笔钱；
//   - refundRowFor 一族：一单只有一张退款单时，failed 的那张能不能重开。

// refundPlan 是一次退款的准入结论：订单快照 + 这单已有的退款单。
//
// existing 为 nil 表示这单还没建过退款单；非 nil 时只可能是 failed——
// 其余状态在 planRefund 里就被拒掉了，不会走到建单/重开这一步。
type refundPlan struct {
	order    mysql.RefundOrder
	existing *mysql.RefundRow
}

// planRefund 读这单已有的退款单，决定本次是"新建"还是"重开"。
//
// 已有退款单不是 failed 时直接拒绝，且文案按状态区分：requested/processing 是
// "钱还没退、流程没走完"，success 是"钱退过了"。都回一句"已退过款"，
// 运营会把 processing 误当成已到账，也就不会再去商户后台点那一下。
func (s *RefundService) planRefund(ctx context.Context, order mysql.RefundOrder) (refundPlan, error) {
	row, err := s.repo.RefundByOrderNo(ctx, order.OrderNo)
	if errors.Is(err, mysql.ErrNotFound) {
		return refundPlan{order: order}, nil
	}
	if err != nil {
		return refundPlan{}, fmt.Errorf("service: 查询已有退款单失败: %w", err)
	}
	if row.Status != mysql.RefundFailed {
		return refundPlan{}, rejectRefundStatus(order.OrderNo, row.Status)
	}
	return refundPlan{order: order, existing: &row}, nil
}

// rejectRefundStatus 按已有退款单的状态给出拒绝理由。
//
// 三种状态对应三种完全不同的下一步：processing 要去商户后台把退款点完再回来确认，
// success 什么都不用做，requested 只能等平台回包/刷新列表。文案不分开，
// 运营就只能在"已退过款"里猜，最常见的后果是把没退成的单当成退成了。
func rejectRefundStatus(orderNo, status string) error {
	switch status {
	case mysql.RefundProcessing:
		return invalidInput("service: 订单 %s 的退款正在处理中（需在商户后台完成退款后点确认）", orderNo)
	case mysql.RefundSuccess:
		return invalidInput("service: 订单 %s 已退款完成，不能重复退款", orderNo)
	default:
		// requested 是建单后、平台回包前的中转态，同样不允许再发起一次。
		return invalidInput("service: 订单 %s 已退过款", orderNo)
	}
}

// refundRowFor 拿到本次退款要用的那一行：没有就新建，failed 的那行原地重开。
//
// 为什么要重开而不是直接报错：failed 是平台**这一次**拒绝（余额不足、单笔超限、
// 风控），钱一分没退、订单还是 paid，补足之后完全应该能再退。
// 以前这里回"已退过款"，等于让这张单永久锁死，只能改库。
func (s *RefundService) refundRowFor(
	ctx context.Context, plan refundPlan, in RefundRequest,
) (mysql.RefundRow, error) {
	if plan.existing != nil {
		return s.reopenRefund(ctx, plan.order, in)
	}
	return s.createRefundRow(ctx, plan.order, in)
}

// createRefundRow 建退款单；撞 uk_order_no 说明并发请求已经建过了，按它的状态分流。
func (s *RefundService) createRefundRow(
	ctx context.Context, order mysql.RefundOrder, in RefundRequest,
) (mysql.RefundRow, error) {
	row := mysql.RefundRow{
		OrderNo: order.OrderNo, RefundNo: s.newRefundNo(),
		AmountCents: order.AmountCents, Reason: truncateRefundMsg(in.Reason, 255),
		Status: mysql.RefundRequested, Operator: strings.TrimSpace(in.Operator),
	}
	if _, err := s.repo.CreateRefund(ctx, row); err != nil {
		if !errors.Is(err, mysql.ErrRefundExists) {
			return mysql.RefundRow{}, fmt.Errorf("service: 建退款单失败: %w", err)
		}
		return s.reuseOnConflict(ctx, order, in)
	}
	return row, nil
}

// reuseOnConflict 处理"建单撞上唯一键"：另一个请求已经替这单建好了退款单。
//
// 这时不能一律回"已退过款"——对方建完很快就失败（平台拒绝得足够快）时，
// 本次请求其实是合法的重试；按对方那行的真实状态决定，才不会把重试挡掉。
func (s *RefundService) reuseOnConflict(
	ctx context.Context, order mysql.RefundOrder, in RefundRequest,
) (mysql.RefundRow, error) {
	plan, err := s.planRefund(ctx, order)
	if err != nil {
		return mysql.RefundRow{}, err
	}
	if plan.existing == nil {
		// 冲突行在两次查询之间消失了（当前没有删除路径）。报"已退过款"比盲目再插一次安全。
		return mysql.RefundRow{}, invalidInput("service: 订单 %s 已退过款", order.OrderNo)
	}
	return s.reopenRefund(ctx, order, in)
}

// reopenRefund 把上一轮失败的退款单原地重开，再驱动一次平台退款。
//
// 复用同一行、但换新退款单号：uk_order_no 决定了不能新建行；而 uk_refund_no
// 决定了新单号不能和历史撞。更重要的是语义——单号是运营在商户后台重新操作、
// 重新对账的凭据，沿用旧号会让两次不同的退款尝试在同一条对账记录里混成一笔。
func (s *RefundService) reopenRefund(
	ctx context.Context, order mysql.RefundOrder, in RefundRequest,
) (mysql.RefundRow, error) {
	row, err := s.repo.ReopenFailedRefund(ctx, order.OrderNo, s.newRefundNo(),
		strings.TrimSpace(in.Operator), s.now())
	if errors.Is(err, mysql.ErrRefundNotFailed) {
		// 读完之后状态被别人推进了（并发确认 / 另一次重开）：回落成"已退过款"，
		// 让运营刷新列表看当前真实状态，而不是拿一份过期快照再退一次。
		return mysql.RefundRow{}, invalidInput(
			"service: 订单 %s 已退过款（退款单状态刚被其它操作改变，请刷新后重试）", order.OrderNo)
	}
	if err != nil {
		return mysql.RefundRow{}, fmt.Errorf("service: 重开退款单失败: %w", err)
	}
	return row, nil
}

// crossCheckAmount 用平台查单确认这笔钱真的收到过，并交叉校验金额。
//
// 三种结论必须分开，混在一起就会退出一笔不该退的钱：
//   - 查不到结论（超时、接口未开通）→ 放行 + 审计。运营已经决定要退的单，
//     不该被一次网络抖动挡住；
//   - 平台明确未支付 → 拒绝。本地 paid 而平台查无此笔支付，说明这条订单来自
//     伪造回调、串单，或对账已经把它判成 missing_paid / platform_unpaid；
//     这种单平台侧没有可退的交易，退出去的钱是我们自己垫的，
//     而本地还会记成"已退款 + 会员天数已扣回"，账上完全看不出来；
//   - 平台给出金额且与本地不符 → 拒绝（串单 / 改价，退错钱比退不了更严重）。
func (s *RefundService) crossCheckAmount(ctx context.Context, order mysql.RefundOrder) error {
	if !s.enabled() {
		// 未接商户（本地演示 / 未开支付）没有平台可问，只能信本地状态。
		return nil
	}
	qr, err := s.pay.queryOrder(ctx, order.OrderNo)
	if err != nil {
		// 超时或接口未开通：没有结论，不等于"没付款"。放行并留一条审计，
		// 让对账时能看出这笔单是在"平台无法确认"的前提下退的。
		s.log(ctx, order.OrderNo, order.AmountCents, "refund:query-failed")
		return nil
	}
	if !qr.Paid {
		s.log(ctx, order.OrderNo, order.AmountCents, "refund:platform-unpaid")
		return invalidInput(
			"service: 订单 %s 平台查无此笔支付，请先走对账差异处理（missing_paid / platform_unpaid）",
			order.OrderNo)
	}
	if qr.Cents > 0 && qr.Cents != order.AmountCents {
		s.log(ctx, order.OrderNo, order.AmountCents, "refund:amount-mismatch")
		return invalidInput("service: 平台金额 %d 分与订单金额 %d 分不一致，已拒绝退款",
			qr.Cents, order.AmountCents)
	}
	return nil
}
