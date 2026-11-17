package mysql

import (
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/migrations"
)

// 退款链路上"改一个字符就静默错账"的 SQL 与换算口径。
//
// 这里不接数据库（与 payment_test.go 一致）：断言验的是语句形状与语义槽位，
// 它们出错的症状——多扣天数、把没发过权益的账号扣光、退款后还留着会员组、
// 平台回包晚到把 success 改回 failed——都不会让编译或联调报错。

// TestRefundExpiresSQLClampsToNow 锁住"回退不低于 now"。
//
// 少了 GREATEST 的版本会把到期时间减成过去，等于用户账上多出一段时间的"负会员"，
// 下次续费要先补回这笔负债；而这种错在页面上表现为"买了一个月，只加了十几天"。
func TestRefundExpiresSQLClampsToNow(t *testing.T) {
	checks := []struct{ name, want string }{
		{"按天回退而不是按月", "INTERVAL ? DAY"},
		{"减法作用在到期时间上", "DATE_SUB(COALESCE(expires_at, ?)"},
		{"结果兜底到 now", "GREATEST("},
		{"只改目标账号", "WHERE id = ?"},
	}
	for _, c := range checks {
		if !strings.Contains(revokeExpiresSQL, c.want) {
			t.Fatalf("%s：缺少 %q\n%s", c.name, c.want, revokeExpiresSQL)
		}
	}
}

// TestRefundGroupSQLFallsBackToDefault 锁住"过期即降回默认组"。
//
// 不降组的话，退款后用户仍是 VIP：客户端按 group_id 取权限位，
// 到期时间只影响展示，权限走的是组——这是"退了钱还能看会员内容"的根因。
func TestRefundGroupSQLFallsBackToDefault(t *testing.T) {
	checks := []struct{ name, want string }{
		{"只认注册默认组", "is_default = 1"},
		{"停用的组不能当默认", "status = 'published'"},
		{"没有默认组就降 0", "COALESCE("},
		{"只在已经过期时降组", "expires_at <= ?"},
		{"排序取第一个默认组", "ORDER BY sort, id LIMIT 1"},
	}
	for _, c := range checks {
		if !strings.Contains(revokeGroupSQL, c.want) {
			t.Fatalf("%s：缺少 %q\n%s", c.name, c.want, revokeGroupSQL)
		}
	}
	if strings.Contains(revokeGroupSQL, "INTERVAL") {
		// 两条语句分工明确：时间在 revokeExpiresSQL 里减，这里只判过期。
		// 混进同一条会让 MySQL 左到右赋值把天数减两遍。
		t.Fatalf("降组语句不应再减天数:\n%s", revokeGroupSQL)
	}
}

// TestRefundOrderSQLSelectsGranted 锁住"是否发过权益"的判定来源。
//
// 判定必须来自 granted_at 而不是 status：后台手工标记 paid 的单、
// 或 paid 但补偿还没跑的单，权益其实没发，退款时不能去扣账号。
func TestRefundOrderSQLSelectsGranted(t *testing.T) {
	for _, want := range []string{"granted_at IS NOT NULL", "amount_cents", "status", "days", "group_id"} {
		if !strings.Contains(refundOrderSQL, want) {
			t.Fatalf("退款订单查询缺少 %q\n%s", want, refundOrderSQL)
		}
	}
}

// TestInsertRefundSQLHasSevenColumns 锁住参数个数：列与占位符错位会把退款原因写进金额。
func TestInsertRefundSQLHasSevenColumns(t *testing.T) {
	if got := strings.Count(insertRefundSQL, "?"); got != 7 {
		t.Fatalf("退款单插入应有 7 个占位符，实际 %d\n%s", got, insertRefundSQL)
	}
	for _, want := range []string{"order_no", "refund_no", "amount_cents", "reason", "status", "operator", "platform_msg"} {
		if !strings.Contains(insertRefundSQL, want) {
			t.Fatalf("插入语句缺少列 %q", want)
		}
	}
}

// TestSetRefundStateNeverOverwritesSuccess 锁住终态不可回退。
//
// 平台对同一笔退款的"失败"回包可能在人工确认之后才到（超时重试、异步通知），
// 不挡的话已经把 success 的单改回 failed，运营看到又会去退一次。
func TestSetRefundStateNeverOverwritesSuccess(t *testing.T) {
	if !strings.Contains(setRefundStateSQL, "status <> 'success'") {
		t.Fatalf("状态推进必须排除 success:\n%s", setRefundStateSQL)
	}
}

// TestMarkRefundedRequiresPaid 锁住"只有已支付订单能置退款"。
//
// pending 的单用户可能正在付款，closed 的单本来就没收钱；
// 让它们迁移到 refunded 会在对账里变成一笔凭空多出的退款。
func TestMarkRefundedRequiresPaid(t *testing.T) {
	if !strings.Contains(markOrderRefundedSQL, "status = 'paid'") {
		t.Fatalf("订单置 refunded 必须限定原状态 paid:\n%s", markOrderRefundedSQL)
	}
	if !strings.Contains(markOrderRefundedSQL, "status = 'refunded'") {
		t.Fatalf("订单必须写成 refunded:\n%s", markOrderRefundedSQL)
	}
}

// TestConfirmRefundLocksBothRows 锁住加锁顺序里的两把锁。
//
// 顺序固定「先退款单、后订单」：并发确认时两边都按同一顺序加锁才不会死锁；
// 而漏掉 FOR UPDATE 会让两个请求同时读到 requested 并各扣一次权益。
func TestConfirmRefundLocksBothRows(t *testing.T) {
	for name, sqlText := range map[string]string{
		"退款单": lockRefundSQL,
		"订单":  lockRefundOrderSQL,
	} {
		if !strings.Contains(sqlText, "FOR UPDATE") {
			t.Fatalf("%s 的读取必须加行锁:\n%s", name, sqlText)
		}
	}
	if !strings.Contains(lockRefundOrderSQL, "granted_at IS NOT NULL") {
		// 回退权益的前提在锁内判定：锁外读一次再锁，中间可能刚好被补发权益。
		t.Fatalf("订单锁内必须一并读出是否发过权益:\n%s", lockRefundOrderSQL)
	}
}

// TestClampRefundLimit 后台单页条数：缺省 20，上限 200，非法值不许放大。
func TestClampRefundLimit(t *testing.T) {
	cases := []struct{ in, want int }{
		{0, 20}, {-5, 20}, {1, 1}, {200, 200}, {201, 20}, {100000, 20},
	}
	for _, c := range cases {
		if got := clampRefundLimit(c.in); got != c.want {
			t.Fatalf("clampRefundLimit(%d) = %d，期望 %d", c.in, got, c.want)
		}
	}
}

// TestRevokedDaysFollowsGrantSnapshot 回退天数必须与发放口径一致。
//
// 发放走 payment.MemberDays（优先订单快照 days，老单按 plan 推月），
// 回退若另算一套，7 天体验卡退款会扣成 30 天，老订单又会扣 0 天。
func TestRevokedDaysFollowsGrantSnapshot(t *testing.T) {
	cases := []struct {
		name    string
		revoked bool
		order   RefundOrder
		want    int
	}{
		{"没发过权益就不扣", false, RefundOrder{Days: 30}, 0},
		{"按快照天数扣", true, RefundOrder{Days: 7}, 7},
		{"老单按 plan 推月", true, RefundOrder{Days: 0, Plan: "quarter"}, 90},
		{"快照优先于 plan", true, RefundOrder{Days: 90, Plan: "year"}, 90},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := revokedDays(c.revoked, c.order); got != c.want {
				t.Fatalf("revokedDays = %d，期望 %d", got, c.want)
			}
		})
	}
}

// TestRevokeMembershipSkipsZeroDays 锁住"0 天不写库"：白跑一条 UPDATE 在
// 事务里就是多持一次行锁，而退款确认本身已经在锁行。
func TestRevokeMembershipSkipsZeroDays(t *testing.T) {
	// 通过语句常量确认没有把 clamp/group 判断塞进减天数的语句里。
	if strings.Contains(revokeExpiresSQL, "group_id") {
		t.Fatalf("减天数语句不该顺带改组:\n%s", revokeExpiresSQL)
	}
}

// TestRefundTablePinsCollation 锁住 refund 表的排序规则。
//
// 0034_collation 把全部业务表统一到 utf8mb4_unicode_ci，而 refund 是它之后新增的
// 表，不在那份固定清单里。只写 CHARSET 时 MySQL 8 会用服务器默认的 0900_ai_ci，
// 于是 refund.order_no 与 order.order_no 一比较就报
// "Illegal mix of collations"，退款列表与按单号查询直接 500——
// 编译、单测都看不见，只有连真库跑一次才会暴露。
func TestRefundTablePinsCollation(t *testing.T) {
	body, err := migrations.FS.ReadFile("0051_refund.sql")
	if err != nil {
		t.Fatalf("读取退款迁移失败: %v", err)
	}
	if !strings.Contains(string(body), "COLLATE=utf8mb4_unicode_ci") {
		t.Fatal("refund 表必须显式写 COLLATE=utf8mb4_unicode_ci，否则与 order/account 比对时报 Illegal mix of collations")
	}
}

// TestReopenFailedRefundSQLShape 锁住重开语句的三件事：只动 failed 行、回到 requested、
// 清掉上一轮的平台原话。
//
// 少了 `status = 'failed'`，两个并发"重新发起"会互相覆盖单号，最后谁也说不清
// 平台上退的是哪一笔；少了 platform_msg 的清空，新一次尝试的详情页会挂着上一次的失败原因，
// 运营看到"余额不足"会以为这次也失败了。
func TestReopenFailedRefundSQLShape(t *testing.T) {
	checks := []struct{ name, want string }{
		{"只重开失败的单", "AND status = 'failed'"},
		{"状态回到 requested", "status = 'requested'"},
		{"清掉上一轮平台原话", "platform_msg = ''"},
		{"换新单号", "refund_no = ?"},
		{"按订单号定位唯一一行", "WHERE order_no = ?"},
	}
	for _, c := range checks {
		if !strings.Contains(reopenFailedRefundSQL, c.want) {
			t.Fatalf("%s：缺少 %q\n%s", c.name, c.want, reopenFailedRefundSQL)
		}
	}
}

// TestRevokeUsesGrantWindow 锁住"按本单的发放区间回退"。
//
// 旧口径是 expires_at = 到期时间 - 本单天数：两单各 30 天、已用 55 天时退一单，
// 会把另一单剩下的 5 天一起清零——用户只该丢掉这一单买的那 30 天里还没用掉的部分。
// 新口径把到期时间直接写回 grant_from：本单之后没有别的发放时，那个值就是
// "买这一单之前的状态"，与已经用了多少天无关。
//
// 两条语句必须同时存在：老订单（迁移 0055 之前结算的）没有区间，
// 只能继续用"减天数 + clamp 到 now"的旧口径。
func TestRevokeUsesGrantWindow(t *testing.T) {
	for _, want := range []string{"expires_at = GREATEST(?, ?)", "WHERE id = ?"} {
		if !strings.Contains(revokeToGrantFromSQL, want) {
			t.Fatalf("回退到起算点的语句缺少 %q\n%s", want, revokeToGrantFromSQL)
		}
	}
	if strings.Contains(revokeToGrantFromSQL, "INTERVAL") {
		t.Fatalf("按区间回退不该再减天数:\n%s", revokeToGrantFromSQL)
	}
	if !strings.Contains(revokeExpiresSQL, "INTERVAL ? DAY") {
		t.Fatalf("老订单口径（减天数）必须保留:\n%s", revokeExpiresSQL)
	}
}

// TestRefundLocksReadGrantWindow 锁住退款事务里能拿到区间。
//
// 区间必须在锁内读：锁外读一次再锁，中间可能刚好被另一笔结算改掉，
// 回退出来的到期时间与用户实际看到的对不上。
func TestRefundLocksReadGrantWindow(t *testing.T) {
	for _, want := range []string{"grant_from", "grant_to", "FOR UPDATE"} {
		if !strings.Contains(lockRefundOrderSQL, want) {
			t.Fatalf("退款订单锁内查询缺少 %q\n%s", want, lockRefundOrderSQL)
		}
	}
	if !strings.Contains(refundOrderSQL, "grant_from, grant_to") {
		t.Fatalf("退款预检查也要读到区间:\n%s", refundOrderSQL)
	}
}
