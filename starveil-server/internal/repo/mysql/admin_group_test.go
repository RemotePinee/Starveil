package mysql

import (
	"errors"
	"strings"
	"testing"
)

// 删会员组前的引用检查：组下还有套餐就拒删。
//
// 这里不接数据库，验的是「该不该拒」这半句（planRefsError 是纯函数）
// 与「数的是哪些套餐」（SQL 常量）。漏掉这条检查的症状不会让编译失败：
// 组删掉了，套餐还指着它，下单照样成功，grantMembershipSQL 写进一个
// 不存在的 group_id——用户「到期时间有了、会员组是空的」，权限位全丢。

// TestPlanRefsErrorRejectsDelete 有套餐引用时必须拒删，且文案要能让运营照着做。
func TestPlanRefsErrorRejectsDelete(t *testing.T) {
	err := planRefsError(2)
	if !errors.Is(err, ErrGroupHasPlans) {
		t.Fatalf("必须能 errors.Is 认出来（service 层靠它原样上抛），实际 %v", err)
	}
	msg := err.Error()
	if !strings.Contains(msg, "2") {
		t.Fatalf("文案要说明还有几个套餐，实际 %q", msg)
	}
	// 「去价目表把它们下架」是运营唯一能执行的动作，缺了这句他只能来问开发。
	if !strings.Contains(msg, "价目表") {
		t.Fatalf("文案要说清去哪儿处理这些套餐，实际 %q", msg)
	}
	// 后台的 errorText 会把 mysql: / service: 开头的串换成「保存失败，请重试」。
	if strings.HasPrefix(msg, "mysql:") || strings.HasPrefix(msg, "service:") {
		t.Fatalf("规则类错误不能带技术前缀，实际 %q", msg)
	}
}

// TestPlanRefsErrorAllowsDelete 没有套餐引用时正常放行。
func TestPlanRefsErrorAllowsDelete(t *testing.T) {
	if err := planRefsError(0); err != nil {
		t.Fatalf("组下没有套餐就该允许删除，实际 %v", err)
	}
}

// TestGroupPlanRefsSQLCountsLivePlans 锁住统计口径：只数 published / draft。
//
// offline 的套餐已经停售，删组不会让任何可售链路出问题；把历史停售套餐也数进来，
// 等于逼运营为了删一个空组去逐条下架陈年套餐。
func TestGroupPlanRefsSQLCountsLivePlans(t *testing.T) {
	if !strings.Contains(groupPlanRefsSQL, "FROM member_plan") {
		t.Fatalf("引用检查查错表了（要查 member_plan，不是 account）:\n%s", groupPlanRefsSQL)
	}
	if !strings.Contains(groupPlanRefsSQL, "group_id = ?") {
		t.Fatalf("引用检查缺 where 条件（会变成「任何组都不能删」）:\n%s", groupPlanRefsSQL)
	}
	if !strings.Contains(groupPlanRefsSQL, "status IN ('published','draft')") {
		t.Fatalf("必须只数在架/草稿套餐:\n%s", groupPlanRefsSQL)
	}
}
