package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 日对账：把某一天创建的**全部**订单逐笔与平台核对，差异落 reconcile_diff。
//
// 与 payment_reconcile_test.go 的区别：那边的 ReconcilePending 只补结算 pending 单，
// 这边的 DailyReconcile 只记录差异、不动账——所以断言的是"记了哪种差异"，
// 而不是"结算了几单"。

// reconcilePlatform 起一个能带金额的假查单接口。
//
// payment_reconcile_test.go 的 payPlatform 只回状态，够测补结算；
// 金额不一致是日对账才关心的一类差异，必须让平台把 money 带回来。
// bad 非空时，那个单号返回一段非 JSON，用来模拟平台超时/坏包。
func reconcilePlatform(t *testing.T, paid bool, money, bad string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if bad != "" && r.URL.Query().Get("out_trade_no") == bad {
			_, _ = w.Write([]byte("not-json"))
			return
		}
		status := "0"
		if paid {
			status = "1"
		}
		_, _ = w.Write([]byte(`{"code":1,"data":{"status":"` + status + `","money":"` + money + `"}}`))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// fakeDayRepo 在回调 fake 的基础上补上对账需要的三个方法。
//
// 嵌入而不是再写一份 PaymentRepo 实现：回调侧的四个方法已由 fakePayRepo 承担，
// 这里只需要观察"按天取单、差异落库、查单回写"的调用形状。
type fakeDayRepo struct {
	*fakePayRepo
	dayOrders  []mysql.PayOrder
	dayFrom    time.Time
	dayTo      time.Time
	dayAfterID int64
	dayLimit   int
	dayErr     error

	diffs []mysql.ReconcileDiff
	// alreadySaved 为 true 时模拟 uk_order_day_kind 命中：写入成功但不是新差异。
	alreadySaved bool
	saveErr      error
	saveCall     int
	checked      []int64
}

func (f *fakeDayRepo) OrdersCreatedBetween(
	_ context.Context, from, to time.Time, afterID int64, limit int,
) ([]mysql.PayOrder, error) {
	f.dayFrom, f.dayTo, f.dayAfterID, f.dayLimit = from, to, afterID, limit
	if f.dayErr != nil {
		return nil, f.dayErr
	}
	out := make([]mysql.PayOrder, 0, len(f.dayOrders))
	for _, o := range f.dayOrders {
		if o.ID > afterID && len(out) < limit {
			out = append(out, o)
		}
	}
	return out, nil
}

func (f *fakeDayRepo) SaveReconcileDiff(_ context.Context, d mysql.ReconcileDiff) (bool, error) {
	f.saveCall++
	if f.saveErr != nil {
		return false, f.saveErr
	}
	f.diffs = append(f.diffs, d)
	return !f.alreadySaved, nil
}

func (f *fakeDayRepo) MarkOrdersChecked(_ context.Context, ids []int64, _ time.Time) error {
	f.checked = append(f.checked, ids...)
	return nil
}

var reconcileTestDay = time.Date(2026, 11, 16, 0, 0, 0, 0, time.Local) //nolint:gochecknoglobals // 测试固定日期，只读

func newDaySvc(repo *fakeDayRepo, api string) *PaymentService {
	return NewPaymentService(repo, PaymentConfig{PID: "1001", Key: payTestKey, API: api})
}

// TestDailyReconcileRecordsAmountMismatch 双方都付了、金额不等 → amount_mismatch。
func TestDailyReconcileRecordsAmountMismatch(t *testing.T) {
	srv := reconcilePlatform(t, true, "1.00", "")
	repo := &fakeDayRepo{fakePayRepo: &fakePayRepo{}, dayOrders: []mysql.PayOrder{
		{ID: 1, OrderNo: "SF-A", Status: "paid", AmountCents: 990},
	}}
	res, err := newDaySvc(repo, srv.URL).DailyReconcile(
		context.Background(), reconcileTestDay, 10, 0)
	if err != nil || res.Checked != 1 || res.Diffs != 1 {
		t.Fatalf("应检查 1 单并记 1 条差异，实际 (%d, %d, %v)", res.Checked, res.Diffs, err)
	}
	d := repo.diffs[0]
	if d.Kind != mysql.DiffAmountMismatch {
		t.Fatalf("差异类型应为 amount_mismatch，实际 %q", d.Kind)
	}
	if d.LocalAmountCents != 990 || d.PlatformAmountCents != 100 {
		t.Fatalf("金额必须是分：本地 990 / 平台 100，实际 %d / %d",
			d.LocalAmountCents, d.PlatformAmountCents)
	}
	if d.Day != "2026-11-16" {
		t.Fatalf("对账归属日应为订单创建日，实际 %q", d.Day)
	}
}

// TestDailyReconcileRecordsMissingPaid 本地未支付、平台已付 → missing_paid。
//
// 这是日对账与 ReconcilePending 重叠的那一类，但这里只记差异不动账：
// 关单后迟到的钱该补发还是该退，得人判断，代码猜错就是资损。
func TestDailyReconcileRecordsMissingPaid(t *testing.T) {
	srv := reconcilePlatform(t, true, "9.90", "")
	repo := &fakeDayRepo{fakePayRepo: &fakePayRepo{}, dayOrders: []mysql.PayOrder{
		{ID: 7, OrderNo: "SF-CLOSED", Status: "closed", AmountCents: 990},
	}}
	res, err := newDaySvc(repo, srv.URL).DailyReconcile(
		context.Background(), reconcileTestDay, 10, 0)
	if err != nil || res.Diffs != 1 {
		t.Fatalf("应记 1 条差异，实际 (%d, %v)", res.Diffs, err)
	}
	if repo.diffs[0].Kind != mysql.DiffMissingPaid {
		t.Fatalf("差异类型应为 missing_paid，实际 %q", repo.diffs[0].Kind)
	}
	if repo.diffs[0].PlatformStatus != platformPaid {
		t.Fatalf("平台状态应为 paid，实际 %q", repo.diffs[0].PlatformStatus)
	}
}

// TestDailyReconcileRecordsPlatformUnpaid 本地已发权益、平台没付 → platform_unpaid。
//
// 已 paid 的单也必须核，就是为了这一类：没有任何回调会再来纠正它。
func TestDailyReconcileRecordsPlatformUnpaid(t *testing.T) {
	srv := reconcilePlatform(t, false, "0.00", "")
	repo := &fakeDayRepo{fakePayRepo: &fakePayRepo{}, dayOrders: []mysql.PayOrder{
		{ID: 3, OrderNo: "SF-PAID", Status: "paid", AmountCents: 990},
	}}
	res, err := newDaySvc(repo, srv.URL).DailyReconcile(
		context.Background(), reconcileTestDay, 10, 0)
	if err != nil || res.Diffs != 1 {
		t.Fatalf("应记 1 条差异，实际 (%d, %v)", res.Diffs, err)
	}
	if repo.diffs[0].Kind != mysql.DiffPlatformUnpaid {
		t.Fatalf("差异类型应为 platform_unpaid，实际 %q", repo.diffs[0].Kind)
	}
}

// TestDailyReconcileLeavesConsistentOrderAlone 账已平的单不写差异。
func TestDailyReconcileLeavesConsistentOrderAlone(t *testing.T) {
	srv := reconcilePlatform(t, true, "9.90", "")
	repo := &fakeDayRepo{fakePayRepo: &fakePayRepo{}, dayOrders: []mysql.PayOrder{
		{ID: 1, OrderNo: "SF-OK", Status: "paid", AmountCents: 990},
		// 已退款是终局：平台侧不回报退款，再比对只会每天刷一条噪声。
		{ID: 2, OrderNo: "SF-REFUND", Status: "refunded", AmountCents: 990},
	}}
	res, err := newDaySvc(repo, srv.URL).DailyReconcile(
		context.Background(), reconcileTestDay, 10, 0)
	if err != nil || res.Checked != 2 || res.Diffs != 0 {
		t.Fatalf("对平的账不该记差异，实际 (%d, %d, %v)", res.Checked, res.Diffs, err)
	}
	if repo.saveCall != 0 {
		t.Fatalf("没有差异时不该调用写库，实际 %d 次", repo.saveCall)
	}
}

// TestDailyReconcileQueryFailureIsNotADiff 平台超时/坏包不能记成差异。
//
// 拿不到平台结论时写一条差异，等于把网络抖动变成"待人工处置"，噪声会把真问题淹没。
func TestDailyReconcileQueryFailureIsNotADiff(t *testing.T) {
	srv := reconcilePlatform(t, true, "9.90", "SF-BAD")
	repo := &fakeDayRepo{fakePayRepo: &fakePayRepo{}, dayOrders: []mysql.PayOrder{
		{ID: 1, OrderNo: "SF-BAD", Status: "paid", AmountCents: 990},
	}}
	res, err := newDaySvc(repo, srv.URL).DailyReconcile(
		context.Background(), reconcileTestDay, 10, 0)
	if err != nil || res.Checked != 1 || res.Diffs != 0 {
		t.Fatalf("查询失败不该记差异，实际 (%d, %d, %v)", res.Checked, res.Diffs, err)
	}
	if joined := strings.Join(repo.logs, ","); !strings.Contains(joined, "reconcile:query-failed") {
		t.Fatalf("查询失败必须留审计，实际 %v", repo.logs)
	}
}

// TestDailyReconcileSameDayIsIdempotent 同一天重跑不产生重复差异。
//
// 唯一性由 uk_order_day_kind 保证，服务层只需保证"每单每天只写一次"这个调用形状：
// 重跑时写入命中唯一键变成 UPDATE，返回 false，因此新增差异数必须是 0。
func TestDailyReconcileSameDayIsIdempotent(t *testing.T) {
	srv := reconcilePlatform(t, true, "9.90", "")
	repo := &fakeDayRepo{fakePayRepo: &fakePayRepo{}, dayOrders: []mysql.PayOrder{
		{ID: 1, OrderNo: "SF-CLOSED", Status: "closed", AmountCents: 990},
	}}
	svc := newDaySvc(repo, srv.URL)
	if res, err := svc.DailyReconcile(
		context.Background(), reconcileTestDay, 10, 0); err != nil || res.Diffs != 1 {
		t.Fatalf("第一次应记 1 条差异，实际 (%d, %v)", res.Diffs, err)
	}
	repo.alreadySaved = true // 库里已有这条差异：重跑命中唯一键
	res, err := svc.DailyReconcile(context.Background(), reconcileTestDay, 10, 0)
	if err != nil || res.Checked != 1 || res.Diffs != 0 {
		t.Fatalf("重跑应是 1 检查 / 0 新增，实际 (%d, %d, %v)", res.Checked, res.Diffs, err)
	}
	if repo.saveCall != 2 {
		t.Fatalf("每单每天只写一次，两次运行共 2 次写库，实际 %d", repo.saveCall)
	}
}

// TestDailyReconcilePansWholeDayAndMarksChecked 翻页核完一整天，并回写查单时间。
//
// 时间窗是本地时区的左闭右开：day 当天 0 点到次日 0 点；
// 回写 last_checked_at 让 5 分钟内的 pending 兜底批不再重复打同一张单。
func TestDailyReconcilePansWholeDayAndMarksChecked(t *testing.T) {
	srv := reconcilePlatform(t, true, "9.90", "")
	repo := &fakeDayRepo{fakePayRepo: &fakePayRepo{}, dayOrders: []mysql.PayOrder{
		{ID: 1, OrderNo: "SF-1", Status: "paid", AmountCents: 990},
		{ID: 2, OrderNo: "SF-2", Status: "paid", AmountCents: 990},
		{ID: 3, OrderNo: "SF-3", Status: "paid", AmountCents: 990},
	}}
	res, err := newDaySvc(repo, srv.URL).DailyReconcile(
		context.Background(), reconcileTestDay, 2, 0) // 单页 2 条 → 必须翻到第二页
	if err != nil || res.Checked != 3 {
		t.Fatalf("应翻页核完 3 单，实际 (%d, %v)", res.Checked, err)
	}
	// 一页不满就结束，说明当天没有更多单：不能误报"还有没核完的"，
	// 否则调度器永远不写已核完标记，每天反复重跑同一天。
	if res.Remaining || res.AfterID != 3 {
		t.Fatalf("核完应 remaining=false 且游标停在最后一条，实际 %+v", res)
	}
	if !repo.dayFrom.Equal(reconcileTestDay) || !repo.dayTo.Equal(reconcileTestDay.AddDate(0, 0, 1)) {
		t.Fatalf("时间窗应为当天 [0点, 次日0点)，实际 [%v, %v)", repo.dayFrom, repo.dayTo)
	}
	if len(repo.checked) != 3 {
		t.Fatalf("应回写 3 张单的查单时间，实际 %v", repo.checked)
	}
}

// TestDailyReconcileSkipsWhenNotConfigured 未配置支付：返回 (0,0,nil) 且不查库。
//
// 没开支付的部署照样每天跑调度器，返回错误会让日志每天一条告警，把真故障淹没。
func TestDailyReconcileSkipsWhenNotConfigured(t *testing.T) {
	repo := &fakeDayRepo{fakePayRepo: &fakePayRepo{}, dayOrders: []mysql.PayOrder{{ID: 1}}}
	res, err := NewPaymentService(repo, PaymentConfig{}).DailyReconcile(
		context.Background(), reconcileTestDay, 10, 0)
	if res.Checked != 0 || res.Diffs != 0 || res.Remaining || err != nil {
		t.Fatalf("未配置支付应返回零值，实际 %+v / %v", res, err)
	}
	if !repo.dayFrom.IsZero() || repo.saveCall != 0 {
		t.Fatal("未配置支付不该查库或写差异")
	}
}

// TestDailyReconcileReportsRemainingWhenTruncated 单日超过单批上限时必须回报"没核完"。
//
// P1-6 的核心回归：旧实现到上限直接 break，返回的仍是 (count, diffs, nil)，
// 调用方分不出"核完了"和"只核了前 2000 单"，于是把这一天记成已完成——
// 第 2000 单之后的账再也不会被核，日志里连一句提示都没有。
//
// 这里用 2001 单把上限真的跑满：断言 Remaining=true、游标停在最后一条被核的单上，
// 再用这个游标续跑，剩下的 1 单必须落到下一批里。
func TestDailyReconcileReportsRemainingWhenTruncated(t *testing.T) {
	srv := reconcilePlatform(t, true, "9.90", "")
	orders := make([]mysql.PayOrder, 0, reconcileDayHardCap+1)
	for i := 1; i <= reconcileDayHardCap+1; i++ {
		orders = append(orders, mysql.PayOrder{
			ID: int64(i), OrderNo: fmt.Sprintf("SF-%04d", i), Status: "paid", AmountCents: 990,
		})
	}
	repo := &fakeDayRepo{fakePayRepo: &fakePayRepo{}, dayOrders: orders}
	svc := newDaySvc(repo, srv.URL)
	res, err := svc.DailyReconcile(context.Background(), reconcileTestDay, 0, 0)
	if err != nil {
		t.Fatalf("对账不应失败：%v", err)
	}
	if res.Checked != reconcileDayHardCap || !res.Remaining {
		t.Fatalf("应核满 %d 单且标记未完成，实际 checked=%d remaining=%v",
			reconcileDayHardCap, res.Checked, res.Remaining)
	}
	if res.AfterID != int64(reconcileDayHardCap) {
		t.Fatalf("续跑游标应是第 %d 单，实际 %d", reconcileDayHardCap, res.AfterID)
	}
	next, err := svc.DailyReconcile(context.Background(), reconcileTestDay, 0, res.AfterID)
	if err != nil || next.Checked != 1 || next.Remaining {
		t.Fatalf("续跑应核完剩下 1 单，实际 (%d, %v, %v)", next.Checked, next.Remaining, err)
	}
	if next.AfterID != int64(reconcileDayHardCap+1) {
		t.Fatalf("续跑后游标应到最后一条，实际 %d", next.AfterID)
	}
}

// TestDailyReconcileResumesAfterGivenID 断点之后的单才是本批的输入。
//
// ORDER BY id 只保证顺序、不保留进度：调用方不下传 afterID 的话，每一轮都从
// 当天第一条重来，截断永远停在同一个位置，后面的单永远轮不到。
func TestDailyReconcileResumesAfterGivenID(t *testing.T) {
	srv := reconcilePlatform(t, true, "9.90", "")
	repo := &fakeDayRepo{fakePayRepo: &fakePayRepo{}, dayOrders: []mysql.PayOrder{
		{ID: 1, OrderNo: "SF-1", Status: "paid", AmountCents: 990},
		{ID: 2, OrderNo: "SF-2", Status: "paid", AmountCents: 990},
		{ID: 3, OrderNo: "SF-3", Status: "paid", AmountCents: 990},
	}}
	res, err := newDaySvc(repo, srv.URL).DailyReconcile(context.Background(), reconcileTestDay, 10, 2)
	if err != nil || res.Checked != 1 || res.AfterID != 3 || res.Remaining {
		t.Fatalf("应从 id=2 之后只核 1 单，实际 %+v / %v", res, err)
	}
	if len(repo.checked) != 1 || repo.checked[0] != 3 {
		t.Fatalf("只该回写 id=3 的查单时间，实际 %v", repo.checked)
	}
}

// TestClassifyDiff 覆盖判定规则的边界：顺序、金额 0、退款终态。
func TestClassifyDiff(t *testing.T) {
	cases := []struct {
		name   string
		status string
		local  int64
		qr     QueryResult
		want   string
	}{
		{"本地已付平台未付", "paid", 990, QueryResult{}, mysql.DiffPlatformUnpaid},
		{"本地关闭平台已付", "closed", 990, QueryResult{Paid: true, Cents: 990}, mysql.DiffMissingPaid},
		{"本地待付平台已付", "pending", 990, QueryResult{Paid: true, Cents: 990}, mysql.DiffMissingPaid},
		{"双方已付金额不等", "paid", 990, QueryResult{Paid: true, Cents: 100}, mysql.DiffAmountMismatch},
		{"平台没给金额只跳过金额校验", "paid", 990, QueryResult{Paid: true}, ""},
		{"账已平", "paid", 990, QueryResult{Paid: true, Cents: 990}, ""},
		{"退款是终态", "refunded", 990, QueryResult{Paid: true, Cents: 990}, ""},
		{"退款且平台未付也不记", "refunded", 990, QueryResult{}, ""},
	}
	for _, c := range cases {
		if got, _ := classifyDiff(c.status, c.local, c.qr); got != c.want {
			t.Fatalf("%s：期望 %q，实际 %q", c.name, c.want, got)
		}
	}
}
