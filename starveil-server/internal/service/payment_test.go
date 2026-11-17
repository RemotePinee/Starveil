package service

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/payment"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

const payTestKey = "k-test"

type fakePayRepo struct {
	order    mysql.PayOrder
	orderErr error

	// 主动查单：pending 是本批待核对订单；pendingFrom/To/Limit 记下服务层
	// 实际传的时间窗与批量，用来断言"太新的单不查"。
	pending      []mysql.PayOrder
	pendingErr   error
	pendingFrom  time.Time
	pendingTo    time.Time
	pendingLimit int

	marked     bool // SettleOrder 返回 applied
	granted    int
	logs       []string
	markCall   int
	settleNos  []string
	settleDays []int
}

func (f *fakePayRepo) OrderAmount(context.Context, string) (mysql.PayOrder, error) {
	return f.order, f.orderErr
}

func (f *fakePayRepo) PendingOrdersForReconcile(
	_ context.Context, newerThan, olderThan time.Time, limit int,
) ([]mysql.PayOrder, error) {
	f.pendingFrom, f.pendingTo, f.pendingLimit = newerThan, olderThan, limit
	return f.pending, f.pendingErr
}

func (f *fakePayRepo) SettleOrder(_ context.Context, orderNo, _ string, days int, _ time.Time) (bool, error) {
	f.markCall++
	f.settleNos = append(f.settleNos, orderNo)
	f.settleDays = append(f.settleDays, days)
	if !f.marked {
		return false, nil
	}
	f.granted++
	return true, nil
}

func (f *fakePayRepo) LogCallback(_ context.Context, _, _, _ string, _, _ bool, _ int64, result string) {
	f.logs = append(f.logs, result)
}

func signedCallback(mutate func(url.Values)) url.Values {
	v := url.Values{}
	v.Set("pid", "1001")
	v.Set("trade_no", "T-1")
	v.Set("out_trade_no", "SF-1")
	v.Set("type", "alipay")
	v.Set("name", "月卡")
	v.Set("money", "9.90")
	v.Set("trade_status", "TRADE_SUCCESS")
	if mutate != nil {
		mutate(v)
	}
	plain := map[string]string{
		"pid": v.Get("pid"), "trade_no": v.Get("trade_no"), "out_trade_no": v.Get("out_trade_no"),
		"type": v.Get("type"), "name": v.Get("name"), "money": v.Get("money"),
		"trade_status": v.Get("trade_status"),
	}
	v.Set("sign", payment.Sign(plain, payTestKey))
	v.Set("sign_type", "MD5")
	return v
}

func newPaySvc(repo *fakePayRepo) *PaymentService {
	return NewPaymentService(repo, PaymentConfig{PID: "1001", Key: payTestKey, API: "http://127.0.0.1:1"})
}

func TestNotifyRejectsBadSignature(t *testing.T) {
	repo := &fakePayRepo{}
	raw := signedCallback(func(v url.Values) { v.Set("money", "999.00") }) // 改金额不改签名
	err := newPaySvc(repo).Notify(context.Background(), raw)
	if !errors.Is(err, ErrPayRejected) {
		t.Fatalf("改金额必须拒绝，得到 %v", err)
	}
}

func TestNotifyRejectsAmountMismatch(t *testing.T) {
	repo := &fakePayRepo{order: mysql.PayOrder{AmountCents: 100}} // 订单 1 元
	raw := signedCallback(nil)                                    // 回调 9.90
	if err := newPaySvc(repo).Notify(context.Background(), raw); !errors.Is(err, ErrPayRejected) {
		t.Fatalf("金额与订单不一致必须拒绝，得到 %v", err)
	}
	if repo.granted != 0 {
		t.Fatal("被拒绝的回调不能发放权益")
	}
}

func TestNotifyRejectsWhenQueryFails(t *testing.T) {
	// 查单地址指向不可达端口：伪造回调即使签名与金额都对，也必须被拦下
	repo := &fakePayRepo{order: mysql.PayOrder{AmountCents: 990, AccountID: 1}}
	if err := newPaySvc(repo).Notify(context.Background(), signedCallback(nil)); !errors.Is(err, ErrPayRejected) {
		t.Fatalf("查单失败必须拒绝，得到 %v", err)
	}
	if repo.granted != 0 || repo.markCall != 0 {
		t.Fatal("查单失败时不应改订单或发权益")
	}
}

func TestNotifyRequiresTradeSuccess(t *testing.T) {
	repo := &fakePayRepo{order: mysql.PayOrder{AmountCents: 990}}
	raw := signedCallback(func(v url.Values) { v.Set("trade_status", "WAIT_BUYER_PAY") })
	if err := newPaySvc(repo).Notify(context.Background(), raw); !errors.Is(err, ErrPayRejected) {
		t.Fatalf("未支付状态必须拒绝，得到 %v", err)
	}
}

func TestNotifyRejectsWhenNotConfigured(t *testing.T) {
	svc := NewPaymentService(&fakePayRepo{}, PaymentConfig{})
	if err := svc.Notify(context.Background(), signedCallback(nil)); !errors.Is(err, ErrPayNotConfigured) {
		t.Fatalf("未配置时必须拒绝，得到 %v", err)
	}
}

func TestNotifyUnknownOrder(t *testing.T) {
	repo := &fakePayRepo{orderErr: mysql.ErrNotFound}
	if err := newPaySvc(repo).Notify(context.Background(), signedCallback(nil)); !errors.Is(err, ErrPayRejected) {
		t.Fatalf("订单不存在必须拒绝，得到 %v", err)
	}
}

func TestMemberDaysPrefersOrderSnapshot(t *testing.T) {
	cases := []struct {
		order mysql.PayOrder
		want  int
	}{
		{mysql.PayOrder{Days: 7, Plan: "week"}, 7},      // 7 天体验卡：按快照，不按 week 推月
		{mysql.PayOrder{Days: 90, Plan: "quarter"}, 90}, // 季卡 90 天
		{mysql.PayOrder{Days: 0, Plan: "year"}, 360},    // 老订单：12 个月 × 30 天
		{mysql.PayOrder{Days: 0, Plan: ""}, 30},         // 老订单且 plan 为空：1 个月兜底
	}
	for _, c := range cases {
		if got := memberDaysOf(c.order); got != c.want {
			t.Fatalf("days=%d plan=%q 期望 %d 天，实际 %d", c.order.Days, c.order.Plan, c.want, got)
		}
	}
}
