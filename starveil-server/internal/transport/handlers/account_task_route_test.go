package handlers

import (
	"net/http"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/transport"
)

// TestRedeemPlanRoute 正式名必须注册、旧别名必须已经下线。
//
// R5 的回归点：`v1.user/group` 是"升级会员组"时代的名字，实际语义是
// "按 member_plan.points_price 扣积分 + 按 plan.days 发会员"。客户端已切到正式名，
// 别名随之删除——所以这条断言的方向和过渡期相反：
// 如果 `group` 还能查到，说明别名删漏了，又变成两条路径同时可用的新老共存；
// 如果 `redeemPlan` 查不到，客户端会静默拿到 9001（分发器对未注册 action 的兜底），
// 表现是"点了兑换没反应"，而且客户端不会报错。
func TestRedeemPlanRoute(t *testing.T) {
	d := transport.NewDispatcher()
	(&Account{}).RegisterTask(d)

	if _, ok := d.Lookup(http.MethodPost, "v1.user", "redeemPlan"); !ok {
		t.Fatal("正式名 v1.user/redeemPlan 未注册")
	}
	if _, ok := d.Lookup(http.MethodPost, "v1.user", "group"); ok {
		t.Fatal("旧别名 v1.user/group 仍注册着：客户端已切到正式名，这一行应当删掉")
	}
}
