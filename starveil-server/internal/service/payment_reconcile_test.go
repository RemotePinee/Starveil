package service

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 主动查单（reconcile）：回调丢失时的兜底路径。
//
// 与 payment_test.go 的 fakePayRepo 共用同一份仓库假实现；单独成文件是因为
// 这些用例关心的是「查单时机、批量、单笔失败隔离」，与回调验签不是一回事。

// payPlatform 起一个假的易支付查单接口。
//
// status 对每个单号返回 (支付状态, 是否能解析)：返回 false 时回一段非 JSON，
// 用来模拟"平台超时/返回坏包"这一种单笔失败。
func payPlatform(t *testing.T, status func(orderNo string) (string, bool)) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		st, ok := status(r.URL.Query().Get("out_trade_no"))
		if !ok {
			_, _ = w.Write([]byte("not-json"))
			return
		}
		_, _ = w.Write([]byte(`{"code":1,"data":{"status":"` + st + `"}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newReconcileSvc(repo *fakePayRepo, api string) *PaymentService {
	return NewPaymentService(repo, PaymentConfig{PID: "1001", Key: payTestKey, API: api})
}

// TestReconcileSkipsWhenNotConfigured 未配置支付：返回 0 且不查库。
//
// 没开支付的部署照样跑调度器，这条路径每分钟都会调一次；
// 返回错误会让日志里每分钟一条告警，把真正的故障淹没。
func TestReconcileSkipsWhenNotConfigured(t *testing.T) {
	repo := &fakePayRepo{pending: []mysql.PayOrder{{OrderNo: "SF-1"}}}
	n, err := NewPaymentService(repo, PaymentConfig{}).ReconcilePending(context.Background(), 10)
	if n != 0 || err != nil {
		t.Fatalf("未配置支付应返回 (0, nil)，实际 (%d, %v)", n, err)
	}
	if repo.pendingLimit != 0 || repo.markCall != 0 {
		t.Fatal("未配置支付不该查库或结算")
	}
}

// TestReconcileSettlesPaidOrder 平台说已支付 → 走与回调完全相同的结算路径。
//
// 断言三件事：用的是订单上的天数快照（不是现推月）、只结算一次、
// 审计写 accept:reconcile（对账时能与回调的 accept 分开）。
func TestReconcileSettlesPaidOrder(t *testing.T) {
	srv := payPlatform(t, func(string) (string, bool) { return "1", true })
	repo := &fakePayRepo{
		marked:  true,
		pending: []mysql.PayOrder{{OrderNo: "SF-P", AmountCents: 990, Plan: "week", Days: 7}},
	}
	n, err := newReconcileSvc(repo, srv.URL).ReconcilePending(context.Background(), 10)
	if n != 1 || err != nil {
		t.Fatalf("应补结算 1 单，实际 (%d, %v)", n, err)
	}
	if repo.markCall != 1 || repo.settleNos[0] != "SF-P" {
		t.Fatalf("结算调用错误: markCall=%d nos=%v", repo.markCall, repo.settleNos)
	}
	if repo.settleDays[0] != 7 {
		t.Fatalf("天数必须取订单快照 7，实际 %d", repo.settleDays[0])
	}
	if len(repo.logs) == 0 || repo.logs[len(repo.logs)-1] != "accept:reconcile" {
		t.Fatalf("审计应记录 accept:reconcile，实际 %v", repo.logs)
	}
}

// TestReconcileLeavesUnpaidOrder 平台说未支付 → 不结算，也不写审计。
func TestReconcileLeavesUnpaidOrder(t *testing.T) {
	srv := payPlatform(t, func(string) (string, bool) { return "0", true })
	repo := &fakePayRepo{pending: []mysql.PayOrder{{OrderNo: "SF-U", AmountCents: 990, Days: 30}}}
	n, err := newReconcileSvc(repo, srv.URL).ReconcilePending(context.Background(), 10)
	if n != 0 || err != nil {
		t.Fatalf("未支付不该补结算，实际 (%d, %v)", n, err)
	}
	if repo.markCall != 0 {
		t.Fatal("未支付不能调用结算")
	}
	if len(repo.logs) != 0 {
		t.Fatalf("未支付是常态，不应写审计，实际 %v", repo.logs)
	}
}

// TestReconcileWindowExcludesFreshOrders 锁住时间窗：
// 上界是 now-2min（刚创建 1 分钟的单在收银台里，查了也是未支付），
// 下界是 now-7d（更老的单不再白打平台接口）。
func TestReconcileWindowExcludesFreshOrders(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.Local)
	repo := &fakePayRepo{}
	svc := newReconcileSvc(repo, "http://127.0.0.1:1")
	svc.now = func() time.Time { return now }
	if _, err := svc.ReconcilePending(context.Background(), 7); err != nil {
		t.Fatalf("空批次不该报错: %v", err)
	}
	if !repo.pendingFrom.Equal(now.Add(-reconcileMaxAge)) {
		t.Fatalf("下界应为 now-7d，实际 %v", repo.pendingFrom)
	}
	if !repo.pendingTo.Equal(now.Add(-reconcileMinAge)) {
		t.Fatalf("上界应为 now-2min（1 分钟的单不在本批），实际 %v", repo.pendingTo)
	}
	if repo.pendingLimit != 7 {
		t.Fatalf("批量应原样下发，实际 %d", repo.pendingLimit)
	}
}

// TestReconcileContinuesAfterQueryFailure 单笔查单失败不能中断整批。
//
// 第一单返回坏包（解码失败），第二单已支付：必须仍然结算第二单，
// 并在审计里留下 reconcile:query-failed 供排查。
func TestReconcileContinuesAfterQueryFailure(t *testing.T) {
	srv := payPlatform(t, func(no string) (string, bool) {
		if no == "SF-BAD" {
			return "", false
		}
		return "1", true
	})
	repo := &fakePayRepo{marked: true, pending: []mysql.PayOrder{
		{OrderNo: "SF-BAD", AmountCents: 100},
		{OrderNo: "SF-OK", AmountCents: 990, Days: 30},
	}}
	n, err := newReconcileSvc(repo, srv.URL).ReconcilePending(context.Background(), 10)
	if n != 1 || err != nil {
		t.Fatalf("应补结算 1 单，实际 (%d, %v)", n, err)
	}
	if repo.markCall != 1 || repo.settleNos[0] != "SF-OK" {
		t.Fatalf("应跳过坏单结算好单，实际 markCall=%d nos=%v", repo.markCall, repo.settleNos)
	}
	joined := strings.Join(repo.logs, ",")
	if !strings.Contains(joined, "reconcile:query-failed") || !strings.Contains(joined, "accept:reconcile") {
		t.Fatalf("审计应同时有失败与成功两条，实际 %v", repo.logs)
	}
}

// TestReconcileAlreadySettled 结算返回 applied=false（回调抢先）时不能重复计数。
func TestReconcileAlreadySettled(t *testing.T) {
	srv := payPlatform(t, func(string) (string, bool) { return "1", true })
	repo := &fakePayRepo{
		marked:  false, // SettleOrder 返回 false：订单已被回调结算过
		pending: []mysql.PayOrder{{OrderNo: "SF-D", AmountCents: 990, Days: 30}},
	}
	n, err := newReconcileSvc(repo, srv.URL).ReconcilePending(context.Background(), 10)
	if n != 0 || err != nil {
		t.Fatalf("已结算的单不该计数，实际 (%d, %v)", n, err)
	}
	if len(repo.logs) == 0 || repo.logs[len(repo.logs)-1] != "accept:reconcile-skipped" {
		t.Fatalf("应记录跳过审计，实际 %v", repo.logs)
	}
}
