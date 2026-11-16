package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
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
	order, err := h.svc.CreateOrder(r.Context(), id,
		parseFloat(amountOf(r)), r.PostFormValue("payment"),
		r.PostFormValue("plan"), atoi(r.PostFormValue("group_id")))
	if err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OK(w, toOrderCreateDTO(order))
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
		r.PostFormValue("card_no"), r.PostFormValue("card_pwd"))
	if err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	// 客户端 BuyCardResultDto：membership_end 是秒级时间戳，card_value 是卡面值
	transport.OK(w, dto.BuyCardResp{
		Msg: "兑换成功", CardType: kind, CardValue: value,
		MembershipEnd: dto.UnixSeconds(expires),
	})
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

// amountOf 取充值金额：客户端表单字段是 price，旧插件传 amount，两条都认。
func amountOf(r *http.Request) string {
	if v := r.PostFormValue("price"); v != "" {
		return v
	}
	return r.PostFormValue("amount")
}
