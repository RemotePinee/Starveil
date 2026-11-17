package payment

import "testing"

// TestMemberDays 锁住"订单天数优先、老订单回退推月"的口径。
//
// 支付回调、后台手工标记、调度补偿三条路径都调它：任何一处改成 31 天
// 或"月数×30 覆盖天数"，不同入口发的会员时长就会不一致。
func TestMemberDays(t *testing.T) {
	cases := []struct {
		name string
		days int
		plan string
		want int
	}{
		{"7 天体验卡按快照", 7, "week", 7},
		{"90 天季卡按快照", 90, "quarter", 90},
		{"老订单年卡推月", 0, "year", 360},
		{"老订单季卡推月", 0, "m3", 90},
		{"老订单未知套餐兜底一个月", 0, "", 30},
	}
	for _, c := range cases {
		if got := MemberDays(c.days, c.plan); got != c.want {
			t.Fatalf("%s：期望 %d 天，实际 %d", c.name, c.want, got)
		}
	}
}
