package mysql

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"
)

// 积分兑换的语句形状与参数口径。
//
// 这里不接数据库：这些断言验的是「用哪列、发多少天、写什么事由」，
// 它们出错的症状（少发天数、和旧口径混流水、续费撞唯一键）都不会让编译失败。

// TestPlanByIDSQLReadsPointsPrice 锁住定价查询带上了积分价。
//
// 少了这一列，Scan 会直接报错（列数不匹配），但更常见的是有人"顺手"把它从
// SELECT 里删掉好让老库跑起来——那样兑换拿到的 PointsPrice 恒为 0，
// 表现是「所有套餐都不能积分兑换」，而且不会报任何错。
func TestPlanByIDSQLReadsPointsPrice(t *testing.T) {
	if !strings.Contains(planByIDSQL, "points_price") {
		t.Fatalf("定价查询缺少 points_price:\n%s", planByIDSQL)
	}
	// 现金定价不能因为多了积分价就放松：金额仍由 DECIMAL 精确换算。
	if !strings.Contains(planByIDSQL, "CAST(ROUND(price_yuan * 100) AS SIGNED)") {
		t.Fatalf("现金价换算被改动:\n%s", planByIDSQL)
	}
}

// TestPlanRedeemReason 锁住流水事由换成了新的口径。
//
// 沿用 group_upgrade 的话，按 reason 统计「积分兑换了多少单」会把旧模型的
// 升级记录一起算进来，而两者的成交价根本不是一套。
func TestPlanRedeemReason(t *testing.T) {
	if planRedeemReason != "plan_redeem" {
		t.Fatalf("流水事由必须是 plan_redeem，实际 %q", planRedeemReason)
	}
	if planRedeemReason == "group_upgrade" {
		t.Fatal("不能沿用旧模型的 group_upgrade")
	}
}

// TestRedeemPointsDelta 断言扣分参数：负数、按积分价、ref 带套餐 id 与纳秒。
//
// ref 不能留空：落库为 NULL 的话，points_ledger 里就只剩 reason=plan_redeem 与时间，
// 事后问「这 500 积分换的是哪一档」再也答不上来（会员变更是累加到期时间的，反推不出档位）。
func TestRedeemPointsDelta(t *testing.T) {
	plan := PlanPrice{ID: 7, GroupID: 3, Days: 30, PointsPrice: 500}
	at := time.Unix(1763318400, 123456789)
	d := redeemPointsDelta(10086, plan, at)
	if d.accountID != 10086 {
		t.Fatalf("账号写错: %d", d.accountID)
	}
	if d.delta != -500 {
		t.Fatalf("必须按套餐积分价扣成负数，实际 %v", d.delta)
	}
	if d.reason != planRedeemReason {
		t.Fatalf("事由写错: %q", d.reason)
	}
	if d.ref != planRedeemRef(plan.ID, at) || d.ref == "" {
		t.Fatalf("ref 必须是 plan:<套餐id>:<纳秒>，实际 %q", d.ref)
	}
}

// TestPlanRedeemRefIsUniqueAndTraceable 锁住兑换单号的两条性质：
//   - 同账号同套餐连续兑换两次，单号不同——相同就会撞 uk_award，
//     第二笔（续费）整笔事务回滚，表现是「续费报服务异常」；
//   - 单号里能直接读出套餐 id——这才是 ref 存在的意义。
//
// 两次单号只差 1 微秒：秒级时间戳在这个粒度上完全相同，所以精度必须是纳秒。
func TestPlanRedeemRefIsUniqueAndTraceable(t *testing.T) {
	base := time.Unix(1763318400, 0)
	first := planRedeemRef(7, base)
	second := planRedeemRef(7, base.Add(time.Microsecond))
	if first == second {
		t.Fatalf("两次兑换的单号不能相同: %q", first)
	}
	for _, ref := range []string{first, second} {
		parts := strings.Split(ref, ":")
		if len(parts) != 3 || parts[0] != "plan" {
			t.Fatalf("单号格式必须是 plan:<id>:<纳秒>，实际 %q", ref)
		}
		if got, err := strconv.Atoi(parts[1]); err != nil || got != 7 {
			t.Fatalf("单号里的套餐 id 必须能解析出 7，实际 %q（%v）", ref, err)
		}
		if _, err := strconv.ParseInt(parts[2], 10, 64); err != nil {
			t.Fatalf("单号里的时间戳必须能解析，实际 %q（%v）", ref, err)
		}
		if len(ref) > 64 {
			t.Fatalf("单号超出 points_ledger.ref 的 VARCHAR(64): %d", len(ref))
		}
	}
}

// TestRedeemMembershipUsesPlanDays 是「按天发放」的正面用例。
//
// 7 天的「月卡」（period=month）如果按 period 推月，用户会白拿 30 天；
// 这里断言发放请求只填 Days、不填 Months，并且 membershipDays 取到的就是 7。
func TestRedeemMembershipUsesPlanDays(t *testing.T) {
	plan := PlanPrice{ID: 9, GroupID: 4, Period: "month", Days: 7, PointsPrice: 120}
	m := redeemMembership(10086, plan)
	if m.Days != 7 {
		t.Fatalf("发放天数必须取套餐 days，实际 %d", m.Days)
	}
	if m.Months != 0 {
		t.Fatalf("不能填月数（会走老订单的按月口径），实际 %d", m.Months)
	}
	if m.GroupID != 4 || m.AccountID != 10086 {
		t.Fatalf("发放对象错误: %+v", m)
	}
	if got := membershipDays(m); got != 7 {
		t.Fatalf("实际发放天数应为 7，得到 %d", got)
	}
}

// TestRedeemPlanRejectsZeroPointsPrice 是仓库层的兜底：0 积分价的套餐不许兑换。
//
// 服务层已经判过一次，但这里漏判的后果是「0 积分换到一整年会员」，
// 而服务层的判断可能被后来的人挪走（比如重构 redeemablePlan）。
// guard 在 open 事务之前就返回，所以这条用例不需要数据库。
func TestRedeemPlanRejectsZeroPointsPrice(t *testing.T) {
	cases := []struct {
		name string
		plan PlanPrice
	}{
		{"积分价为 0", PlanPrice{ID: 1, GroupID: 3, Days: 30}},
		{"没有天数", PlanPrice{ID: 1, GroupID: 3, PointsPrice: 500}},
		{"没有归组", PlanPrice{ID: 1, Days: 30, PointsPrice: 500}},
	}
	for _, c := range cases {
		_, err := (&AccountRepo{}).RedeemPlan(context.Background(), 10086, c.plan, time.Now())
		if !errors.Is(err, ErrPlanNotRedeemable) {
			t.Fatalf("%s：期望 ErrPlanNotRedeemable，实际 %v", c.name, err)
		}
	}
}

// TestAdminPlanSQLCarriesPointsPrice 挡住「后台存了积分价、表里没写」。
//
// 三条语句各自独立，漏掉任何一条的列都会静默存成默认值 0：
// 列表看不到积分价（运营以为没配）、新增丢失、更新把已有积分价清零。
func TestAdminPlanSQLCarriesPointsPrice(t *testing.T) {
	checks := []struct {
		name string
		sql  string
	}{
		{"列表", adminPlanListSQL},
		{"新增", adminPlanInsertSQL},
		{"更新", adminPlanUpdateSQL},
	}
	for _, c := range checks {
		if !strings.Contains(c.sql, "points_price") {
			t.Fatalf("%s语句缺少 points_price:\n%s", c.name, c.sql)
		}
	}
	// 占位符个数必须和列数一致，否则 upsert 会报 "sql: expected 8 arguments"。
	if n := strings.Count(adminPlanInsertSQL, "?"); n != 8 {
		t.Fatalf("新增占位符应为 8 个，实际 %d:\n%s", n, adminPlanInsertSQL)
	}
	if n := strings.Count(adminPlanUpdateSQL, "?"); n != 9 {
		t.Fatalf("更新占位符应为 9 个（含 WHERE id），实际 %d:\n%s", n, adminPlanUpdateSQL)
	}
}
