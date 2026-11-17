package handlers

import (
	"fmt"
	"strconv"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// 交易域映射：订单。仓库的时间是格式化字符串、金额同时带元值与整数分、
// 状态是 pending/paid/failed/refunded/closed 五态；客户端要的是字符串金额、
// 秒级时间戳与 0/1/2/3 的状态码。

// toOrderCreateDTO 转下单响应（POST v1.user/order）。
func toOrderCreateDTO(o mysql.OrderRow) dto.OrderCreateResp {
	return dto.OrderCreateResp{
		UserID:      int(o.AccountID),
		OrderCode:   o.OrderNo,
		OrderPrice:  orderPrice(o),
		OrderTime:   dto.UnixSecondsOf(o.CreatedAt),
		OrderPoints: 0,
	}
}

// toOrderStatusDTO 转查单响应（GET v1.user/order?order_code=）。
//
// order_status 四态：0 待支付 / 1 已支付 / 2 已退款 / 3 已关闭或失败。
// 旧实现只把 paid 出 1、其余全归 0：退款单与已关闭的单在客户端都显示成"未支付"，
// 用户看到的是"我明明付过"，客服也分不出他是没付、退过、还是单被关掉了。
// 未知状态归 3——宁可说"已关闭"，也不要把一张状态不明的单说成已支付。
func toOrderStatusDTO(o mysql.OrderRow) dto.OrderStatusResp {
	return dto.OrderStatusResp{
		OrderID:     int(o.ID),
		UserID:      int(o.AccountID),
		OrderStatus: orderStatusCode(o.Status),
		OrderCode:   o.OrderNo,
		OrderPrice:  orderPrice(o),
		OrderTime:   dto.UnixSecondsOf(o.CreatedAt),
	}
}

// orderStatusCode 是"库状态 → 客户端状态码"的唯一映射。
//
// 客户端按数字分支（0 未支付、1 已付、2 已退款、3 已关闭），所以新增状态时必须
// 在这里显式落一格：漏一个就会默认成"已关闭"，而默认成"已支付"更糟。
func orderStatusCode(status string) int {
	switch status {
	case "pending":
		return 0
	case "paid":
		return 1
	case "refunded":
		return 2
	default: // closed / failed / 未知
		return 3
	}
}

// orderPrice 优先用整数分拼金额，没有分时才退回 amount。
//
// amount_cents 是金额的真相（建单就按分写，回调比对也用它），整数除法拼出来的
// 字符串不会有 "29.899999" 这种浮点尾巴；amount 只服务迁移前的老单。
func orderPrice(o mysql.OrderRow) string {
	if o.PriceCents > 0 {
		return centsString(o.PriceCents)
	}
	return moneyString(o.Amount)
}

// centsString 把整数分拼成「元.分」。
//
// 不用 float64(cents)/100 再格式化：那正是"29.90 变成 29.899999"的来路，
// 而金额字符串会原样显示在支付页上。负数按绝对值处理（订单金额不会为负，
// 真正为负时也宁可显示正数而不是 "-0.-5" 这种畸形串）。
func centsString(cents int64) string {
	if cents < 0 {
		cents = -cents
	}
	return strconv.FormatInt(cents/100, 10) + "." + fmt.Sprintf("%02d", cents%100)
}

// moneyString 保留两位小数：客户端把 `order_price` 当字符串展示，
// "10" 与 "10.00" 在支付页是两种观感，统一成后者。
func moneyString(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}
