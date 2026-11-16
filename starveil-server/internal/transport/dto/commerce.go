package dto

// 交易域：卡密、订单、充值/提现提示、广告解锁。
// 对齐客户端 PayDto / WithdrawApplyResultDto / AdRewardDto。

// BuyCardResp —— POST /icciu_api.php/v1.user/buy（卡密兑换）
//
// `msg` 是老后端唯一的提示位（"充值成功，增加积分【100】"），必须保留：
// 新版补的核销字段只是附加信息，不能顶掉它。
type BuyCardResp struct {
	Msg           string `json:"msg"`
	CardType      string `json:"card_type"`
	CardValue     int    `json:"card_value"`
	GroupID       int    `json:"group_id"`
	MembershipEnd int64  `json:"membership_end"`
}

// OrderCreateResp —— POST /icciu_api.php/v1.user/order（创建充值订单）
//
// 与 OrderStatusResp 同路径不同动词、响应体不同，不能合并：
// 下单没有 order_status / order_id，查询才有。
type OrderCreateResp struct {
	UserID      int    `json:"user_id"`
	OrderCode   string `json:"order_code"`
	OrderPrice  string `json:"order_price"`
	OrderTime   int64  `json:"order_time"`
	OrderPoints int    `json:"order_points"`
}

// OrderStatusResp —— GET /icciu_api.php/v1.user/order?order_code=
//
// `order_status == 0` 即未支付（客户端领域层统一判定，服务端不改语义）。
// `order_price` 是字符串（"10.00"），出数字会让客户端解析失败。
type OrderStatusResp struct {
	OrderID      int    `json:"order_id"`
	UserID       int    `json:"user_id"`
	OrderStatus  int    `json:"order_status"`
	OrderCode    string `json:"order_code"`
	OrderPrice   string `json:"order_price"`
	OrderTime    int64  `json:"order_time"`
	OrderPoints  int    `json:"order_points"`
	OrderPayType string `json:"order_pay_type"`
	OrderPayTime int64  `json:"order_pay_time"`
	OrderRemarks string `json:"order_remarks"`
}

// PayTipResp —— GET /icciu_api.php/v1.user/payTip
//
// data 只有 `url`；页面上那句提示在响应壳的 msg 里，所以 handler 用 OKMsg。
type PayTipResp struct {
	URL string `json:"url"`
}

// GoldTipResp —— GET /icciu_api.php/v1.user/goldTip
//
// 这两个字段是**中文散文**而不是数字：客户端正则从 msg 里抠"最低提现N元"、
// 从 info 里抠"可提现金额N元"，抠不到只是降级成 0，不算错误。
type GoldTipResp struct {
	Msg  string `json:"msg"`
	Info string `json:"info"`
}

// WithdrawApplyResp —— POST /icciu_api.php/v1.user/goldWithdrawApply
//
// 成功只表示"申请已提交"，审核结果不在这个响应里。
type WithdrawApplyResp struct {
	Info string `json:"info"`
}

// AdSessionResp —— POST /icciu_api.php/v1.ad/session
//
// `seconds` 是服务端认定的观看时长，完成校验也按它；`video_url` 是这一条广告
// 实际要播的地址，后台换素材不必发版。
type AdSessionResp struct {
	Token    string `json:"token"`
	Seconds  int    `json:"seconds"`
	VideoURL string `json:"video_url"`
}

// AdProgressResp —— POST /icciu_api.php/v1.ad/progress
//
// `ok` 客户端声明为 Int：出布尔会让整个响应解析失败，
// 而出 null（旧实现）会让客户端走 requireData 判成业务失败。
type AdProgressResp struct {
	OK int `json:"ok"`
}

// AdCompleteResp —— POST /icciu_api.php/v1.ad/complete
//
// `unlocked == 1` 才是服务端真写了本集解锁记录，客户端据此重查 checkVodTrySee。
type AdCompleteResp struct {
	Unlocked int `json:"unlocked"`
}
