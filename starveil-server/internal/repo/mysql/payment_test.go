package mysql

import (
	"database/sql"
	"strings"
	"testing"
	"time"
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

// TestGrantMembershipSplitsIntoTwoSteps 锁住"发权益"的新形状：先读起算点（加行锁），
// 再写绝对时间，最后把区间写回订单。
//
// 旧版是一条 UPDATE 里同时算 GREATEST(...) + INTERVAL ? DAY：并发安全，但算不出
// "这次发到哪一天"，退款只能按"总时长减本单天数"回退，多单叠加时会多扣。
// 这几个常量各错一处的症状：少发天数（基数没取 GREATEST）、区间与账号上的到期时间
// 差一个时区（两条 SQL 各算一遍）、重复回调把区间改小（markGrantedSQL 漏了 IS NULL）。
func TestGrantMembershipSplitsIntoTwoSteps(t *testing.T) {
	checks := []struct{ name, sqlText, want string }{
		{"起算点取较大者", grantBaseSQL, "GREATEST(COALESCE(expires_at, ?), ?)"},
		{"起算点必须加行锁", grantBaseSQL, "FOR UPDATE"},
		{"到期时间写绝对值", grantMembershipSQL, "expires_at = ?"},
		{"卡密不动已有组", grantMembershipKeepGroupSQL, "IF(group_id = 0, ?, group_id)"},
	}
	for _, c := range checks {
		if !strings.Contains(c.sqlText, c.want) {
			t.Fatalf("%s：缺少 %q\n%s", c.name, c.want, c.sqlText)
		}
	}
	// 按月发放会把 7 天体验卡抹成 30 天；天数只能在 addDays 里加一次。
	for name, sqlText := range map[string]string{
		"发放": grantMembershipSQL, "起算点": grantBaseSQL,
	} {
		if strings.Contains(sqlText, "MONTH") || strings.Contains(sqlText, "INTERVAL") {
			t.Fatalf("%s语句不该自己算天数:\n%s", name, sqlText)
		}
	}
	// 区间只在第一次发放时写：重复回调不能把 grant_to 改成第二次算出来的值。
	for _, want := range []string{"grant_from = ?", "grant_to = ?", "granted_at IS NULL"} {
		if !strings.Contains(markGrantedSQL, want) {
			t.Fatalf("发放回写缺少 %q\n%s", want, markGrantedSQL)
		}
	}
}

// TestAddDaysKeepsClock 锁住"加天数"的口径：保持时分秒，不按 24 小时折算。
//
// 与 MySQL 的 INTERVAL ? DAY 一致。改成按 24 小时加的话，跨夏令时的账号会差一小时，
// 而 grant_to 是退款回退的唯一依据。
func TestAddDaysKeepsClock(t *testing.T) {
	base := time.Date(2026, 11, 17, 9, 30, 0, 0, time.UTC)
	if got := addDays(base, 30); !got.Equal(time.Date(2026, 12, 17, 9, 30, 0, 0, time.UTC)) {
		t.Fatalf("30 天后应为 12-17 09:30，实际 %s", got)
	}
	if got := addDays(base, 0); !got.Equal(base) {
		t.Fatalf("0 天不该改变到期时间，实际 %s", got)
	}
}

// TestLaterGrantSQLOnlyCountsPaid 锁住"后面还有没有别的发放"的判据。
//
// 少了 status = 'paid'：已退款的后一单仍算"占着时间"，退款就不敢回退到起算点，
// 用户被多扣天数的老问题会回来。
func TestLaterGrantSQLOnlyCountsPaid(t *testing.T) {
	for _, want := range []string{"status = 'paid'", "grant_from >= ?", "order_no <> ?"} {
		if !strings.Contains(laterGrantSQL, want) {
			t.Fatalf("后续发放判定缺少 %q\n%s", want, laterGrantSQL)
		}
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
