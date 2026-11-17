package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 已有退款单的复用（failed 重开）与"平台到底收没收到钱"的护栏。
//
// 这两个判断都不会报错，只会让账静默错下去：一次 failed 把单永久锁死（只能改库），
// 或者把一笔平台根本没收到钱的单退出去（钱从我们账上走，订单却记成已退款）。

// ReopenFailedRefund 是 fakeRefundRepo 对仓库契约的实现。
//
// 按 SQL 的语义重写同一行：换单号、回 requested、换操作人、清平台原话。
// 旧单号必须从 byNo 里消失——"重开换了号"如果还留着旧键，
// 运营旧页面上的确认按钮就会把上一次那笔已经关掉的尝试又推进一次。
func (f *fakeRefundRepo) ReopenFailedRefund(
	_ context.Context, orderNo, refundNo, operator string, now time.Time,
) (mysql.RefundRow, error) {
	row, ok := f.byOrder[orderNo]
	if !ok || row.Status != mysql.RefundFailed {
		return mysql.RefundRow{}, mysql.ErrRefundNotFailed
	}
	delete(f.byNo, row.RefundNo)
	row.RefundNo, row.Status = refundNo, mysql.RefundRequested
	row.Operator, row.PlatformMsg = operator, ""
	row.UpdatedAt = now.Format("2006-01-02 15:04")
	f.byNo[refundNo] = row
	return *row, nil
}

// failedRefund 造一条上一轮被平台拒掉的退款单（余额不足这类可重试的失败）。
func failedRefund(orderNo string) mysql.RefundRow {
	return mysql.RefundRow{
		OrderNo: orderNo, RefundNo: "RF-FAILED-1", AmountCents: 990, Reason: "用户申请退款",
		Status: mysql.RefundFailed, Operator: "admin:1", PlatformMsg: "账户余额不足",
	}
}

// TestRequestRefundReopensFailedRefund：平台拒绝过一次后，补足余额再点"重新发起"
// 必须能再退一次——复用同一行、换新单号、换操作人。
//
// 以前这里撞 uk_order_no 就直接回"已退过款"，而后台 failed 行没有操作按钮，
// 结果这张单只能改库。
func TestRequestRefundReopensFailedRefund(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	old := failedRefund(repo.order.OrderNo)
	// 假仓库改的是同一行（指针），重开之后 old 会被就地重写：先把旧单号存下来。
	oldNo := old.RefundNo

	repo.byOrder[old.OrderNo] = &old
	repo.byNo[old.RefundNo] = &old
	platform := &refundPlatform{amountCents: 990, reply: `{"code":1,"msg":"ok"}`, payKey: payTestKey}
	svc := refundService(t, repo, platform)

	res, err := svc.RequestRefund(context.Background(), RefundRequest{
		OrderNo: repo.order.OrderNo, Reason: "用户申请退款", Operator: "admin:2",
	})
	if err != nil {
		t.Fatalf("failed 的退款单应能重新发起: %v", err)
	}
	if len(repo.created) != 0 {
		t.Fatalf("failed 必须复用同一行，不能新建: created=%v", repo.created)
	}
	if res.RefundNo == oldNo {

		t.Fatalf("重开必须换新单号，仍然是 %q", res.RefundNo)
	}
	if _, ok := repo.byNo[oldNo]; ok {
		t.Fatalf("旧单号必须失效，实际还在 byNo 里")
	}
	row := repo.byOrder[repo.order.OrderNo]
	if row == nil || row.RefundNo != res.RefundNo {
		t.Fatalf("应复用同一行并换上新单号，实际 %+v", row)
	}
	if row.Operator != "admin:2" {
		t.Fatalf("重开应更新操作人为本次发起人，实际 %q", row.Operator)
	}
	if row.PlatformMsg != "" {
		t.Fatalf("上一轮的平台原话应被清空，实际 %q", row.PlatformMsg)
	}
	if res.Status != mysql.RefundSuccess {
		t.Fatalf("平台受理后应为 success，实际 %q", res.Status)
	}
	if platform.seenRefundNo != res.RefundNo {
		t.Fatalf("平台收到的应是新单号，实际 %q", platform.seenRefundNo)
	}
}

// TestRequestRefundRejectsRunningRefund：requested/processing/success 维持拒绝，
// 但文案必须说清卡在哪一步——都回"已退过款"会让 processing 被当成已到账。
func TestRequestRefundRejectsRunningRefund(t *testing.T) {
	cases := []struct{ status, want string }{
		{mysql.RefundRequested, "已退过款"},
		{mysql.RefundProcessing, "正在处理"},
		{mysql.RefundSuccess, "已退款完成"},
	}
	for _, c := range cases {
		t.Run(c.status, func(t *testing.T) {
			repo := newFakeRefundRepo()
			repo.order = paidOrder(990, 30)
			row := mysql.RefundRow{
				OrderNo: repo.order.OrderNo, RefundNo: "RF-1", AmountCents: 990, Status: c.status,
			}
			repo.byOrder[row.OrderNo] = &row
			repo.byNo[row.RefundNo] = &row
			platform := &refundPlatform{amountCents: 990, reply: `{"code":1}`, payKey: payTestKey}
			svc := refundService(t, repo, platform)

			var invalid InvalidInput
			_, err := svc.RequestRefund(context.Background(), RefundRequest{OrderNo: repo.order.OrderNo})
			if !errors.As(err, &invalid) || !strings.Contains(invalid.Msg, c.want) {
				t.Fatalf("%s 应被拒并提示 %q，实际 %v", c.status, c.want, err)
			}
			if platform.calls != 0 || len(repo.created) != 0 {
				t.Fatalf("已有退款单时不该建单或请求平台: calls=%d created=%d",
					platform.calls, len(repo.created))
			}
		})
	}
}

// TestRequestRefundRejectsPlatformUnpaid：平台明确回"未支付"时拒绝，且在建单之前拦住。
//
// 金额故意设成一致：拒绝理由必须是"平台查无此笔支付"，而不是金额不符——
// 伪造回调 / 串单 / 对账判成 platform_unpaid 的单，平台上根本没有可退的交易。
func TestRequestRefundRejectsPlatformUnpaid(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	platform := &refundPlatform{
		amountCents: 990, payStatus: "0", reply: `{"code":1}`, payKey: payTestKey,
	}
	svc := refundService(t, repo, platform)

	var invalid InvalidInput
	_, err := svc.RequestRefund(context.Background(), RefundRequest{OrderNo: repo.order.OrderNo})
	if !errors.As(err, &invalid) || !strings.Contains(invalid.Msg, "对账差异处理") {
		t.Fatalf("平台查无此笔支付必须拒绝并指向对账差异处理，实际 %v", err)
	}
	if len(repo.created) != 0 || platform.calls != 0 {
		t.Fatalf("未支付时不该建单或请求平台: created=%d calls=%d",
			len(repo.created), platform.calls)
	}
	if !hasLog(repo.logs, "refund:platform-unpaid") {
		t.Fatalf("缺 refund:platform-unpaid 审计，实际 %v", repo.logs)
	}
}

// TestRequestRefundAllowsWhenPlatformQueryFails：查单超时 / 未开通时没有结论，
// 不等于"没付款"，仍要放行并留一条审计。
func TestRequestRefundAllowsWhenPlatformQueryFails(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	platform := &refundPlatform{
		amountCents: 990, queryFail: true, reply: `{"code":1,"msg":"ok"}`, payKey: payTestKey,
	}
	svc := refundService(t, repo, platform)

	res, err := svc.RequestRefund(context.Background(), RefundRequest{OrderNo: repo.order.OrderNo})
	if err != nil || res.Status != mysql.RefundSuccess {
		t.Fatalf("查单失败应放行，实际 %v / %+v", err, res)
	}
	if !hasLog(repo.logs, "refund:query-failed") {
		t.Fatalf("缺 refund:query-failed 审计，实际 %v", repo.logs)
	}
}

// TestRefundUnsupportedMsgOnlyMatchesCapabilityGap：只有"没有退款接口"才算能力缺失。
//
// "订单不存在"语义明确是业务拒绝（平台查不到这笔交易，钱不可能退），
// 判成 unsupported 会挂 processing，运营点"确认已退款"就能推成 success——
// 钱一分没退，会员天数却扣回了。
func TestRefundUnsupportedMsgOnlyMatchesCapabilityGap(t *testing.T) {
	cases := []struct {
		msg  string
		want bool
	}{
		{"订单不存在", false},
		{"交易不存在", false},
		{"no such order", false},
		{"该账号无此订单", false},
		{"不支持退款", true},
		{"该版本未开通退款", true},
		{"无退款接口", true},
		{"not support refund", true},
		{"unsupported", true},
	}
	for _, c := range cases {
		if got := refundUnsupportedMsg(c.msg); got != c.want {
			t.Fatalf("refundUnsupportedMsg(%q) = %v，期望 %v", c.msg, got, c.want)
		}
	}
}

// TestRequestRefundOrderNotFoundMarksFailed：平台回"订单不存在"必须落 failed。
//
// 挂成 processing 才是最坏的结果：那条路允许人工确认，于是没退成的钱
// 可以被点成 success。failed 才是可重试、可人工核对的状态。
func TestRequestRefundOrderNotFoundMarksFailed(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	platform := &refundPlatform{
		amountCents: 990, reply: `{"code":0,"msg":"订单不存在"}`, payKey: payTestKey,
	}
	svc := refundService(t, repo, platform)

	_, err := svc.RequestRefund(context.Background(), RefundRequest{OrderNo: repo.order.OrderNo})
	if !errors.Is(err, ErrRefundFailed) || errors.Is(err, ErrRefundManual) {
		t.Fatalf("订单不存在应落 failed 而不是挂人工，实际 %v", err)
	}
	if row := repo.byOrder[repo.order.OrderNo]; row == nil || row.Status != mysql.RefundFailed {
		t.Fatalf("退款单应为 failed，实际 %+v", row)
	}
}
