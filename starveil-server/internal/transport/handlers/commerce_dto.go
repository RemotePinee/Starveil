package handlers

import (
	"strconv"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// 交易域映射：订单。仓库的金额是 float64、时间是格式化字符串、
// 状态是 pending/paid/closed 三态，客户端要的是字符串金额、秒级时间戳与 0/1 状态码。

// toOrderCreateDTO 转下单响应（POST v1.user/order）。
func toOrderCreateDTO(o mysql.OrderRow) dto.OrderCreateResp {
	return dto.OrderCreateResp{
		UserID:      int(o.AccountID),
		OrderCode:   o.OrderNo,
		OrderPrice:  moneyString(o.Amount),
		OrderTime:   dto.UnixSecondsOf(o.CreatedAt),
		OrderPoints: 0,
	}
}

// toOrderStatusDTO 转查单响应（GET v1.user/order?order_code=）。
//
// `order_status == 0` 即未支付，是客户端统一判定口径：只有 'paid' 出 1，
// 'closed' 与 'pending' 都算未支付（已关闭的订单不该被当成已付）。
func toOrderStatusDTO(o mysql.OrderRow) dto.OrderStatusResp {
	status := 0
	if o.Status == "paid" {
		status = 1
	}
	return dto.OrderStatusResp{
		OrderID:     int(o.ID),
		UserID:      int(o.AccountID),
		OrderStatus: status,
		OrderCode:   o.OrderNo,
		OrderPrice:  moneyString(o.Amount),
		OrderTime:   dto.UnixSecondsOf(o.CreatedAt),
	}
}

// moneyString 保留两位小数：客户端把 `order_price` 当字符串展示，
// "10" 与 "10.00" 在支付页是两种观感，统一成后者。
func moneyString(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}
