package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 退款落账两个入口的状态机与失败回包。
//
// 断言的全是"钱和会员有没有被写"，不是"某个函数被调了几次"：
//   - failed 的单被确认 = 会员天数扣回、钱一分没退，用户资损 + 客诉；
//   - requested 的单不带流水号就能确认 = 谁点一下都能扣用户会员时长；
//   - 落账失败还把单号丢掉 = 这张单再没有任何入口（前端只给可确认状态按钮）。
//
// 真实状态机在 mysql.confirmGate（那边有逐分支单测），这里的 fake 照同一张表
// 干活，测的是 service 有没有把流水号、拒绝原因和单号原样传下去。

func refundRowOf(status string) mysql.RefundRow {
	return mysql.RefundRow{
		OrderNo: "SF-20261117000001", RefundNo: "RF-20261117000001",
		AmountCents: 990, Status: status,
	}
}

// TestConfirmRefundRejectsPlatformRefusal：平台明确拒绝过的单不能再被确认。
//
// 这是 R2 的资损口：failed 的语义是"钱一分没退"，把它推成 success 会扣回会员
// 天数而钱留在平台，账面上还什么都看不出来（订单 refunded、退款单 success）。
func TestConfirmRefundRejectsPlatformRefusal(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	row := refundRowOf(mysql.RefundFailed)
	repo.byNo[row.RefundNo] = &row
	svc := NewRefundService(repo, nil)

	var invalid InvalidInput
	if _, err := svc.ConfirmRefund(context.Background(), row.RefundNo, "admin:9", "PT-1"); !errors.As(err, &invalid) {
		t.Fatalf("平台拒绝的单确认应回参数错误，得到 %v", err)
	}
	if !strings.Contains(invalid.Error(), "平台拒绝") || !strings.Contains(invalid.Error(), "重新发起") {
		t.Fatalf("文案要说清是被平台拒绝、下一步是重新发起，实际 %q", invalid.Error())
	}
	if repo.writes != 0 {
		t.Fatalf("被拒绝的确认不能写任何数据，实际写了 %d 次", repo.writes)
	}
	if got := repo.byNo[row.RefundNo]; got.Status != mysql.RefundFailed {
		t.Fatalf("退款单状态被改了: %+v", got)
	}
	if hasLog(repo.logs, "refund:success") {
		t.Fatalf("没落账却写了成功审计: %v", repo.logs)
	}
}

// TestConfirmRefundRequestedNeedsPlatformTradeNo：requested 只说明"单建好了"，
// 平台可能压根没收到请求；没有核对过的流水号就不能扣用户会员。
func TestConfirmRefundRequestedNeedsPlatformTradeNo(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	row := refundRowOf(mysql.RefundRequested)
	repo.byNo[row.RefundNo] = &row
	svc := NewRefundService(repo, nil)

	var invalid InvalidInput
	if _, err := svc.ConfirmRefund(context.Background(), row.RefundNo, "admin:9", "   "); !errors.As(err, &invalid) {
		t.Fatalf("requested 不带流水号应被拒绝，得到 %v", err)
	}
	if !strings.Contains(invalid.Error(), "核对流水") {
		t.Fatalf("文案要指去商户后台核对流水，实际 %q", invalid.Error())
	}
	if repo.writes != 0 || repo.byNo[row.RefundNo].Status != mysql.RefundRequested {
		t.Fatalf("被拒绝的确认不能写任何数据，实际 writes=%d row=%+v",
			repo.writes, repo.byNo[row.RefundNo])
	}

	out, err := svc.ConfirmRefund(context.Background(), row.RefundNo, "admin:9", " PT-20261117 ")
	if err != nil {
		t.Fatalf("带流水号的确认应成功: %v", err)
	}
	if out.Status != mysql.RefundSuccess || out.Already {
		t.Fatalf("结果应为刚成功的 success，实际 %+v", out)
	}
	got := repo.byNo[row.RefundNo]
	if !strings.Contains(got.PlatformMsg, "trade_no=PT-20261117") {
		t.Fatalf("流水号要落进退款单的平台信息，实际 %q", got.PlatformMsg)
	}
	if got.Operator != "admin:9" {
		t.Fatalf("操作人要落到退款单上，实际 %q", got.Operator)
	}
	if !hasLog(repo.logs, "refund:success") {
		t.Fatalf("落账成功要留审计，实际 %v", repo.logs)
	}
}

// TestConfirmRefundProcessingNeedsNoTradeNo：processing 是"平台已受理、运营
// 在商户后台退完了"，这条主路径不能被流水号挡住。
func TestConfirmRefundProcessingNeedsNoTradeNo(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	row := refundRowOf(mysql.RefundProcessing)
	repo.byNo[row.RefundNo] = &row
	svc := NewRefundService(repo, nil)

	out, err := svc.ConfirmRefund(context.Background(), row.RefundNo, "admin:9", "")
	if err != nil {
		t.Fatalf("processing 不带流水号应能确认: %v", err)
	}
	if out.Status != mysql.RefundSuccess || !out.Revoked || out.Days != 30 {
		t.Fatalf("状态与回退天数都不对: %+v", out)
	}
}

// TestRequestRefundSettleFailureKeepsRefundNo：平台说退了、本地没落上。
//
// 这时钱已经离开平台，回包里必须带退款单号与 requested 状态——丢掉单号，
// 运营手里只剩一句"发起退款失败"，而这张单在列表里也没有确认按钮。
func TestRequestRefundSettleFailureKeepsRefundNo(t *testing.T) {
	repo := newFakeRefundRepo()
	repo.order = paidOrder(990, 30)
	repo.confirmErr = errors.New("dial tcp 10.0.0.1:3306: connect: connection refused")
	platform := &refundPlatform{
		amountCents: 990, reply: `{"code":1,"msg":"退款成功"}`, payKey: payTestKey,
	}
	svc := refundService(t, repo, platform)

	res, err := svc.RequestRefund(context.Background(), RefundRequest{
		OrderNo: "SF-20261117000001", Reason: "用户申请退款", Operator: "admin:1",
	})
	if !errors.Is(err, ErrRefundSettleFailed) {
		t.Fatalf("落账失败应返回 ErrRefundSettleFailed，得到 %v", err)
	}
	if res.RefundNo == "" || res.Status != mysql.RefundRequested {
		t.Fatalf("回包必须带单号且状态为 requested，实际 %+v", res)
	}
	if strings.TrimSpace(res.PlatformMsg) == "" {
		t.Fatal("回包要带一句运营能照着做的原因")
	}
	if !hasLog(repo.logs, "refund:confirm-failed") {
		t.Fatalf("缺 refund:confirm-failed 审计，实际 %v", repo.logs)
	}
	row := repo.byOrder["SF-20261117000001"]
	if row == nil || row.Status != mysql.RefundRequested {
		t.Fatalf("落账失败后单子仍应停在 requested，实际 %+v", row)
	}
}
