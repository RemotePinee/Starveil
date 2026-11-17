package mysql

import (
	"database/sql"
	"strings"
	"testing"
)

// 支付链路上"改一个字符就静默错账"的 SQL 与纯函数。
//
// 这里不接数据库：这些断言验的是语句形状与换算口径，它们出错的症状
// （少发天数、关掉已付订单、按现价重算历史单）都不会让编译或联调报错。

// TestPlanByIDOnlySellsPublished 是服务端定价的第一道防线：定价查询本身过滤状态。
//
// 套餐下架后必须立刻买不到，不能靠服务层再查一次 status——那样只要有人
// 漏掉这一步，客户端就能拿一个已停售的 plan_id 按老价格下单。
func TestPlanByIDOnlySellsPublished(t *testing.T) {
	checks := []struct {
		name string
		want string
	}{
		{"只认已上架套餐", "status = 'published'"},
		{"按 id 取", "WHERE id = ?"},
		{"价格由 DECIMAL 精确换算成分", "CAST(ROUND(price_yuan * 100) AS SIGNED)"},
	}
	for _, c := range checks {
		if !strings.Contains(planByIDSQL, c.want) {
			t.Fatalf("%s：SQL 缺少 %q\n%s", c.name, c.want, planByIDSQL)
		}
	}
	// price_cents 在迁移 0041 里已被删除；这里再出现它就是上线即报 Unknown column。
	if strings.Contains(planByIDSQL, "price_cents") {
		t.Fatalf("定价查询引用了已删除的 price_cents 列:\n%s", planByIDSQL)
	}
}

// TestGrantMembershipSQLExtendsByDay 锁住"按天发权益"。
//
// 旧语句是 INTERVAL ? MONTH：7 天体验卡按 plan 推成 1 个月，用户实际拿到 30 天，
// 等于每卖一张体验卡多送 23 天。改回去不会报错，只会悄悄多发。
func TestGrantMembershipSQLExtendsByDay(t *testing.T) {
	if !strings.Contains(grantMembershipSQL, "INTERVAL ? DAY") {
		t.Fatalf("发放会员必须按天:\n%s", grantMembershipSQL)
	}
	if strings.Contains(grantMembershipSQL, "MONTH") {
		t.Fatalf("发放会员不允许再按月:\n%s", grantMembershipSQL)
	}
	// 并发安全的前提：基数必须是"当前到期时间与 now 的较大者"，不是先查再算。
	if !strings.Contains(grantMembershipSQL, "GREATEST(COALESCE(expires_at, ?), ?)") {
		t.Fatalf("缺少并发安全的到期时间基数:\n%s", grantMembershipSQL)
	}
}

// TestMembershipDays 覆盖新老订单的天数口径。
func TestMembershipDays(t *testing.T) {
	cases := []struct {
		name string
		in   Membership
		want int
	}{
		{"新订单按快照天数", Membership{Days: 7, Months: 12}, 7},
		{"老订单回退 months*30", Membership{Days: 0, Months: 12}, 360},
		{"老订单一个月", Membership{Days: 0, Months: 1}, 30},
		{"既无天数也无月数的脏单", Membership{Days: 0, Months: 0}, 30},
	}
	for _, c := range cases {
		if got := membershipDays(c.in); got != c.want {
			t.Fatalf("%s：期望 %d 天，实际 %d", c.name, c.want, got)
		}
	}
}

// TestCloseExpiredOrdersSQLOnlyTouchesPending 锁住关单的两个条件。
//
// 少了 status='pending'：一条迟到的关单会把已支付、甚至正在补发权益的单关掉，
// 用户付了钱却看到「已关闭」。
// 少了 created_at < ?：每轮都会把刚下单、收银台还开着的单关掉。
func TestCloseExpiredOrdersSQLOnlyTouchesPending(t *testing.T) {
	checks := []struct {
		name string
		want string
	}{
		{"只关待支付", "status='pending'"},
		{"只关超时前创建的单", "created_at < ?"},
		{"单批限量", "LIMIT ?"},
		{"目标状态是 closed", "SET status='closed'"},
	}
	for _, c := range checks {
		if !strings.Contains(closeExpiredOrdersSQL, c.want) {
			t.Fatalf("%s：关单 SQL 缺少 %q\n%s", c.name, c.want, closeExpiredOrdersSQL)
		}
	}
	// 不能碰 paid：那是"钱已到账"，无论权益有没有发都不该由关单任务处理。
	if strings.Contains(closeExpiredOrdersSQL, "'paid'") {
		t.Fatalf("关单 SQL 不能涉及已支付订单:\n%s", closeExpiredOrdersSQL)
	}
}

// TestClampCloseLimit 防止单轮关单批量被调用方放大到锁表级别。
func TestClampCloseLimit(t *testing.T) {
	cases := []struct{ in, want int }{
		{0, 200}, {1, 1}, {200, 200}, {500, 500}, {501, 200}, {-3, 200},
	}
	for _, c := range cases {
		if got := clampCloseLimit(c.in); got != c.want {
			t.Fatalf("clampCloseLimit(%d) = %d，期望 %d", c.in, got, c.want)
		}
	}
}

// TestSettleSkipRefusesClosed 是关单与回调的接缝：
// closed / failed 必须按"已处理"跳过，不能让回调把权益补发到已关闭的订单上。
func TestSettleSkipRefusesClosed(t *testing.T) {
	cases := []struct {
		name string
		o    OrderForSettle
		want bool
	}{
		{"待支付：正常结算", OrderForSettle{Status: "pending"}, false},
		{"已支付未发放：补偿路径要补", OrderForSettle{Status: "paid"}, false},
		{"已支付已发放：重复回调跳过", OrderForSettle{Status: "paid", Granted: sql.NullTime{Valid: true}}, true},
		{"超时关单：迟到回调不得补发", OrderForSettle{Status: "closed"}, true},
		{"失败终态：跳过", OrderForSettle{Status: "failed"}, true},
	}
	for _, c := range cases {
		if got := settleSkip(c.o); got != c.want {
			t.Fatalf("%s：期望 skip=%v，实际 %v", c.name, c.want, got)
		}
	}
}

// TestPendingReconcileSQLWindow 锁住主动查单的两个时间条件与状态条件。
//
// 少一个时间条件都会出事：少了上界（2 分钟），刚下单、收银台还开着的单每轮都会被查，
// 平台接口被自己的正常流量打满；少了下界（7 天），死单会被查到天荒地老。
// 少了 status='pending'，会把已支付甚至正在结算的单再查一遍。
func TestPendingReconcileSQLWindow(t *testing.T) {
	checks := []struct {
		name string
		want string
	}{
		{"只看待支付", "status = 'pending'"},
		{"下界：太老不查", "created_at >= ?"},
		{"上界：太新不查", "created_at < ?"},
		{"单批限量", "LIMIT ?"},
	}
	for _, c := range checks {
		if !strings.Contains(pendingReconcileSQL, c.want) {
			t.Fatalf("%s：SQL 缺少 %q\n%s", c.name, c.want, pendingReconcileSQL)
		}
	}
	for _, bad := range []string{"'paid'", "'closed'"} {
		if strings.Contains(pendingReconcileSQL, bad) {
			t.Fatalf("主动查单不能涉及 %s 终态:\n%s", bad, pendingReconcileSQL)
		}
	}
}

// TestClampReconcileLimit 防止调用方把单批查单放大到拖垮 tick 的量级。
func TestClampReconcileLimit(t *testing.T) {
	cases := []struct{ in, want int }{
		{0, 20}, {1, 1}, {20, 20}, {50, 50}, {51, 20}, {-1, 20},
	}
	for _, c := range cases {
		if got := clampReconcileLimit(c.in); got != c.want {
			t.Fatalf("clampReconcileLimit(%d) = %d，期望 %d", c.in, got, c.want)
		}
	}
}
