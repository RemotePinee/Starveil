package payment

import "strings"

// MonthsOf 把套餐标识换算成会员月数。
//
// 放在 domain 而不是 service：后台手工标记支付、调度器补发、支付回调三条路径
// 都要算月数，口径必须只有一份。未知套餐按 1 个月，避免零时长订单。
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
