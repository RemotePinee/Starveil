package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// RegisterCommerce 挂载交易域接口。
func (h *Account) RegisterCommerce(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.user", "payChannels", h.payChannels)
	d.Handle(http.MethodPost, "v1.user", "order", h.createOrder)
	d.Handle(http.MethodGet, "v1.user", "orderList", h.orderList)
	d.Handle(http.MethodGet, "v1.user", "orderDetail", h.orderDetail)
	// 客户端查单走 GET v1.user/order?order_code=（与下单同路径、不同动词）
	d.Handle(http.MethodGet, "v1.user", "order", h.orderDetail)
	d.Handle(http.MethodPost, "v1.user", "buy", h.redeemCard)
	d.Handle(http.MethodPost, "v1.user", "goldWithdrawApply", h.applyWithdraw)
	d.Handle(http.MethodGet, "v1.user", "goldWithdraw", h.withdraws)
}

func (h *Account) payChannels(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.PayChannels(r.Context())
	if err != nil {
		failInternal(w, r, "支付渠道查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

func (h *Account) createOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	// price 是可选的展示价：服务端只拿它判断"价格有没有变"，不参与定价。
	order, err := h.svc.CreateOrder(r.Context(), id, atoi(r.PostFormValue("plan_id")),
		r.PostFormValue("payment"), r.PostFormValue("price"))
	if err != nil {
		orderErrOrFail(w, r, err)
		return
	}
	transport.OK(w, toOrderCreateDTO(order))
}

// orderErrOrFail 给下单的三类失败各自一个状态码。
//
// 409 与 429 必须分开：价格已变要用户"刷新价目表再下单"（数据变了，参数没错），
// 冷却要用户"等 N 秒再点"（参数与数据都没问题）。都归到 400 的话，
// 客户端只能给一句"参数错误"，用户不知道该改什么。
func orderErrOrFail(w http.ResponseWriter, r *http.Request, err error) {
	var te *service.ContentThrottleError
	switch {
	case errors.As(err, &te):
		transport.FailMsg(w, apierr.TooManyRequests, te.UserMessage())
	case errors.Is(err, service.ErrPriceChanged):
		transport.FailMsg(w, apierr.Conflict, "套餐价格已更新，请刷新后重新下单")
	case errors.Is(err, service.ErrPlanUnavailable):
		transport.FailMsg(w, apierr.ParamInvalid, "套餐不存在或已下架")
	case errors.Is(err, service.ErrPayChannelInvalid):
		// 渠道是客户端从 payChannels 列表里选的，传了不存在的说明列表已过期。
		transport.FailMsg(w, apierr.ParamInvalid, "支付渠道不可用，请刷新后重试")
	case errors.Is(err, service.ErrPayNotConfigured):
		// 运营侧还没填商户号：这不是用户能修的事，文案直接说明"暂未开放"，
		// 别让它落进"下单失败"这种让人反复重试的通用提示里。
		transport.FailMsg(w, apierr.ParamInvalid, "支付暂未开放")
	default:
		accountErrOrFail(w, r, "下单失败", err)
	}
}

func (h *Account) orderList(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	list, total, err := h.svc.Orders(r.Context(), id, atoi(r.URL.Query().Get("page")), atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "订单列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

func (h *Account) orderDetail(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	// 客户端传 order_code，旧插件传 order_no，两条都认
	code := r.URL.Query().Get("order_code")
	if code == "" {
		code = r.URL.Query().Get("order_no")
	}
	order, err := h.svc.Order(r.Context(), id, code)
	if err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OK(w, toOrderStatusDTO(order))
}

func (h *Account) redeemCard(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	kind, value, expires, err := h.svc.RedeemCard(r.Context(), id,
		r.PostFormValue("card_no"), r.PostFormValue("card_pwd"), clientIP(r))
	if err != nil {
		cardErrOrFail(w, r, err)
		return
	}
	// 客户端 BuyCardResultDto：membership_end 是秒级时间戳，card_value 是卡面值
	transport.OK(w, dto.BuyCardResp{
		Msg: "兑换成功", CardType: kind, CardValue: value,
		MembershipEnd: dto.UnixSeconds(expires),
	})
}

// cardErrOrFail 让卡密核销的两道频控都落到 429。
//
// accountErrCode 不认识这两种错误（ContentThrottleError 与 ThrottleError 都会落到
// 9500），客户端只能弹"服务器繁忙"，用户不知道等一会儿再来就行。
// 文案也不复用 ContentThrottleError.UserMessage()：它的动作词表只认"下单"，
// 卡密落进去会显示成"发送太频繁"，而这里根本没有"发送"这个动作。
func cardErrOrFail(w http.ResponseWriter, r *http.Request, err error) {
	var cool *service.ContentThrottleError
	if errors.As(err, &cool) {
		transport.FailMsg(w, apierr.TooManyRequests,
			fmt.Sprintf("核销太频繁，请 %d 秒后再试", ceilSeconds(cool.RetryAfter)))
		return
	}
	var attempts *service.ThrottleError
	if errors.As(err, &attempts) {
		transport.FailMsg(w, apierr.TooManyRequests,
			fmt.Sprintf("卡密错误次数过多，请 %d 分钟后再试", ceilMinutes(attempts.RetryAfter)))
		return
	}
	// 其余仍按原来的分流：卡密无效/参数问题是 400，仓库层错误才 500。
	// 不能用 accountErrOrFail 收尾——它只认 ErrWeakInput，会把 ErrCardInvalid
	// 一起打成 500，用户看到"服务异常"而不是"卡密无效"。
	code := accountErrCode(err)
	if code == apierr.Internal {
		failInternal(w, r, "卡密核销失败", err)
		return
	}
	if errors.Is(err, service.ErrCardInvalid) {
		// 通用文案是"参数错误"，用户看着像自己点错了；卡密只有"无效/已用"两种坏结果，
		// 直接说清楚，省一次猜。
		transport.FailMsg(w, code, "卡密无效或已被使用")
		return
	}
	transport.Fail(w, code)
}

// ceilSeconds / ceilMinutes 把剩余等待向上取整成用户能执行的数字。
//
// 向下取整会出现"请 0 秒后再试"；恰好 61 秒时说"1 分钟后再来"又会立刻被拦第二次，
// 用户会以为系统坏了。
func ceilSeconds(d time.Duration) int {
	if n := int((d + time.Second - 1) / time.Second); n > 1 {
		return n
	}
	return 1
}

func ceilMinutes(d time.Duration) int {
	if n := int((d + time.Minute - 1) / time.Minute); n > 1 {
		return n
	}
	return 1
}

func (h *Account) applyWithdraw(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	_, err := h.svc.ApplyWithdraw(r.Context(), mysql.WithdrawRow{
		AccountID:   id,
		Amount:      parseFloat(r.PostFormValue("amount")),
		Method:      r.PostFormValue("method"),
		AccountInfo: r.PostFormValue("account_info"),
		Realname:    r.PostFormValue("realname"),
		Qrcode:      r.PostFormValue("qrcode"),
	})
	if err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	// 客户端 WithdrawApplyResultDto 只读 info：成功只表示"申请已提交"
	transport.OK(w, dto.WithdrawApplyResp{Info: "提交成功"})
}

func (h *Account) withdraws(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	list, err := h.svc.Withdraws(r.Context(), id, atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "提现记录查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// ForceSettle 特批补发：{order_no, trade_no?, operator?}。
//
// 处置对象是日对账里的 missing_paid：30 分钟关单之后平台再补回调会被当成终态拒绝，
// "钱到了但权益没发"只能人工核对账单后点这里补发。
// 路由行由装配方加（建议 "orders/force-settle": {http.MethodPost: r.manage.ForceSettle}），
// 本文件只保证签名是 AdminHandler 需要的 func(http.ResponseWriter, *http.Request)。
func (h *AdminManage) ForceSettle(w http.ResponseWriter, r *http.Request) {
	var in struct {
		OrderNo  string `json:"order_no"`
		TradeNo  string `json:"trade_no"`
		Operator string `json:"operator"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	applied, err := h.svc.ForceSettle(r.Context(), in.OrderNo, in.TradeNo, in.Operator)
	if err != nil {
		failValidateOrInternal(w, r, "特批补发失败", err)
		return
	}
	if !applied {
		transport.FailMsg(w, apierr.ParamInvalid, "订单已处理，未改动")
		return
	}
	transport.OKMsg(w, "已补发权益", map[string]any{"order_no": in.OrderNo})
}
