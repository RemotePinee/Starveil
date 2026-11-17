package payment

import "strings"

// MonthsOf 把套餐标识换算成会员月数。
//
// 只服务改版前的老订单：那时订单上只有 plan 字符串，没有天数快照。
// 新订单一律以订单的 days 为准（见 MemberDays），这个函数不再参与新单定价。
func MonthsOf(plan string) int {
	switch strings.ToLower(strings.TrimSpace(plan)) {
	case "quarter", "m3":
		return 3
	case "year", "yearly", "m12":
		return 12
	default:
		return 1
	}
}

// MemberDays 是这笔订单该发多少天会员。
//
// 订单上的 days 是下单时的套餐快照：7 天体验卡、90 天季卡都能原样表达。
// 只有改版前的老订单 days=0，才回退成按 plan 字符串推月、每月按 30 天算。
//
// 口径放在 domain 而不是各自的 service：支付回调、后台手工标记、调度补偿
// 三条路径必须算出同一个天数，任何一处改成 31 天都会让续费在不同入口差一天。
func MemberDays(days int, plan string) int {
	if days > 0 {
		return days
	}
	return MonthsOf(plan) * 30
}
