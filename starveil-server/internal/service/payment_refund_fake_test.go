package service

import (
	"context"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/payment"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// fakeRefundRepo 是退款仓库的替身。
//
// 它照着 mysql.confirmGate 的同一张状态表实现落账：failed 拒绝、requested 必须
// 带流水号、processing 放行。这样 service 侧断言的是"这笔钱和这段会员到底被
// 写没被写"，而不是"某个函数被调了几次"；真实实现另有 confirmGate 的逐分支
// 单测钉死（见 internal/repo/mysql/refund_confirm_test.go）。
//
// 单独一个文件：payment_refund_test.go 已经贴着 450 行上限，而这个替身本身
// 就是半张状态机，值得单独放。

type fakeRefundRepo struct {
	order      mysql.RefundOrder
	orderErr   error
	byOrder    map[string]*mysql.RefundRow
	byNo       map[string]*mysql.RefundRow
	created    []mysql.RefundRow
	logs       []string
	confirmNos []string
	confirmErr error
	listErr    error
	// writes 记录退款单 / 账号上的写入次数：被状态机拒绝的确认必须一次都不写。
	writes int
	// tradeNos 记录每个确认请求带上来的平台流水号：断言它真的到了仓库这一层。
	tradeNos []string
}

func newFakeRefundRepo() *fakeRefundRepo {
	return &fakeRefundRepo{
		byOrder: map[string]*mysql.RefundRow{},
		byNo:    map[string]*mysql.RefundRow{},
	}
}

func (f *fakeRefundRepo) RefundOrder(context.Context, string) (mysql.RefundOrder, error) {
	return f.order, f.orderErr
}

func (f *fakeRefundRepo) RefundByNo(_ context.Context, refundNo string) (mysql.RefundRow, error) {
	if row, ok := f.byNo[refundNo]; ok {
		return *row, nil
	}
	return mysql.RefundRow{}, mysql.ErrNotFound
}

func (f *fakeRefundRepo) RefundByOrderNo(_ context.Context, orderNo string) (mysql.RefundRow, error) {
	if row, ok := f.byOrder[orderNo]; ok {
		return *row, nil
	}
	return mysql.RefundRow{}, mysql.ErrNotFound
}

func (f *fakeRefundRepo) CreateRefund(_ context.Context, in mysql.RefundRow) (int64, error) {
	if _, ok := f.byOrder[in.OrderNo]; ok {
		return 0, mysql.ErrRefundExists
	}
	row := in
	f.created = append(f.created, row)
	f.byOrder[in.OrderNo] = &row
	f.byNo[in.RefundNo] = &row
	f.writes++
	return int64(len(f.created)), nil
}

func (f *fakeRefundRepo) SetRefundState(_ context.Context, refundNo, status, msg string, _ time.Time) error {
	if row, ok := f.byNo[refundNo]; ok {
		f.writes++
		row.Status, row.PlatformMsg = status, msg
	}
	return nil
}

func (f *fakeRefundRepo) ListRefunds(context.Context, string, int, int) ([]mysql.RefundRow, int, error) {
	return nil, 0, f.listErr
}

// ConfirmRefund 人工确认：requested 必须带流水号（与 mysql 侧一致）。
func (f *fakeRefundRepo) ConfirmRefund(
	_ context.Context, refundNo, operator, platformTradeNo string, _ time.Time,
) (mysql.RefundOutcome, error) {
	return f.settle(refundNo, operator, platformTradeNo, false)
}

// SettleRefund 平台回包确认：平台自己说退了，不需要人工流水号。
func (f *fakeRefundRepo) SettleRefund(
	_ context.Context, refundNo, operator string, _ time.Time,
) (mysql.RefundOutcome, error) {
	return f.settle(refundNo, operator, "", true)
}

// settle 模拟仓库事务：状态不允许就一次都不写，允许才置 success 并回退天数。
func (f *fakeRefundRepo) settle(
	refundNo, operator, tradeNo string, byPlatform bool,
) (mysql.RefundOutcome, error) {
	f.confirmNos = append(f.confirmNos, refundNo)
	f.tradeNos = append(f.tradeNos, tradeNo)
	if f.confirmErr != nil {
		return mysql.RefundOutcome{}, f.confirmErr
	}
	row, ok := f.byNo[refundNo]
	if !ok {
		return mysql.RefundOutcome{}, mysql.ErrNotFound
	}
	out := mysql.RefundOutcome{
		OrderNo: row.OrderNo, RefundNo: refundNo,
		AmountCents: row.AmountCents, Status: mysql.RefundSuccess,
	}
	if row.Status == mysql.RefundSuccess {
		out.Already = true
		return out, nil
	}
	if err := fakeConfirmGate(row.Status, byPlatform, tradeNo); err != nil {
		return mysql.RefundOutcome{}, err
	}
	f.writes++
	row.Status, row.Operator = mysql.RefundSuccess, operator
	row.PlatformMsg = fakePlatformMsg(tradeNo, row.PlatformMsg)
	if f.order.Granted {
		out.Revoked = true
		out.Days = payment.MemberDays(f.order.Days, f.order.Plan)
	}
	return out, nil
}

// fakeConfirmGate 是 mysql.confirmGate 的同一张状态表。
func fakeConfirmGate(status string, byPlatform bool, tradeNo string) error {
	switch status {
	case mysql.RefundProcessing, mysql.RefundSuccess:
		// success 的重放由调用方标 Already，这里只需放行。
		return nil
	case mysql.RefundRequested:
		if byPlatform || tradeNo != "" {
			return nil
		}
		return &mysql.NotConfirmableError{
			Reason: "平台已受理但本地未落账，请先在商户后台核对流水再确认",
		}
	case mysql.RefundFailed:
		return &mysql.NotConfirmableError{
			Reason: "这张退款单是平台拒绝的，钱一分没退，请先重新发起",
		}
	}
	return &mysql.NotConfirmableError{Reason: "退款单状态异常，请刷新列表后重试"}
}

// fakePlatformMsg 复刻 refundDoneMsg 的形状：流水号落进 platform_msg。
func fakePlatformMsg(tradeNo, prev string) string {
	if tradeNo == "" {
		return prev
	}
	return "trade_no=" + tradeNo
}

func (f *fakeRefundRepo) LogCallback(_ context.Context, _, _, _ string, _, _ bool, _ int64, result string) {
	f.logs = append(f.logs, result)
}
