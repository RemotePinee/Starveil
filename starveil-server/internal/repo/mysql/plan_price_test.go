package mysql

import (
	"strings"
	"testing"
)

// 价目表的两个过滤：组下架 → 组不出现，且它的套餐既不能下单也不能兑换。
//
// 这里不接数据库：这些断言验的是「查询条件写没写」，而漏写的症状
// （下架的组照样在价目表里、组下架了套餐还能卖）不会让编译失败，
// 要等到用户付完钱拿到一条指向不存在组的会员记录才会暴露。

// TestPriceListOnlyShowsPublishedGroups 锁住组列表只取上架组。
func TestPriceListOnlyShowsPublishedGroups(t *testing.T) {
	if !strings.Contains(listGroupsSQL, "status = 'published'") {
		t.Fatalf("组列表必须过滤状态，否则下架的组照样出现在价目表里:\n%s", listGroupsSQL)
	}
	if !strings.Contains(listGroupsSQL, "FROM account_group") {
		t.Fatalf("组列表查错表了:\n%s", listGroupsSQL)
	}
}

// TestPlanByIDRequiresPublishedGroup 锁住「组下架 → 套餐不可卖 / 不可兑」。
//
// 只判 member_plan.status 是不够的：套餐只是价格与天数，权益是「归入哪个组」。
// 组下架后套餐还能下单，grantMembershipSQL 就会写进一个停用的 group_id——
// 用户「到期时间有了、会员组是空的」，权限位一条都不生效。
func TestPlanByIDRequiresPublishedGroup(t *testing.T) {
	if !strings.Contains(planByIDSQL, "FROM account_group") {
		t.Fatalf("定价查询必须带上会员组才能判组状态:\n%s", planByIDSQL)
	}
	if !strings.Contains(planByIDSQL, "g.status = 'published'") {
		t.Fatalf("定价查询缺少组状态条件（组下架的套餐仍能下单）:\n%s", planByIDSQL)
	}
	// 子查询必须挂在套餐的 group_id 上，漏掉关联条件就变成「存在任意上架组」。
	if !strings.Contains(planByIDSQL, "g.id = member_plan.group_id") {
		t.Fatalf("组状态子查询缺关联条件，会把所有套餐都放行:\n%s", planByIDSQL)
	}
	// 套餐自身的状态条件必须留着：加组状态不能顶替它。
	if !strings.Contains(planByIDSQL, "AND status = 'published'") {
		t.Fatalf("定价查询缺少套餐状态条件:\n%s", planByIDSQL)
	}
}

// TestPlanByIDKeepsDecimalPrice 挡住「为了加组状态顺手改了金额换算」。
//
// 29.90 的 float64 是 29.899999…，一旦改成在 Go 里乘 100，
// 展示价与成交价永远差一分，对账时查不出来源。
func TestPlanByIDKeepsDecimalPrice(t *testing.T) {
	if !strings.Contains(planByIDSQL, "CAST(ROUND(price_yuan * 100) AS SIGNED)") {
		t.Fatalf("现金价必须在 SQL 里按 DECIMAL 换成分:\n%s", planByIDSQL)
	}
	if strings.Contains(planByIDSQL, "price_cents") {
		t.Fatalf("定价查询引用了迁移 0041 已删除的 price_cents 列:\n%s", planByIDSQL)
	}
}
