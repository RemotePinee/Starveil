package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// RegisterCommerce 挂载交易域接口。
func (h *Account) RegisterCommerce(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.user", "payChannels", h.payChannels)
	d.Handle(http.MethodPost, "v1.user", "order", h.createOrder)
	d.Handle(http.MethodGet, "v1.user", "orderList", h.orderList)
	d.Handle(http.MethodGet, "v1.user", "orderDetail", h.orderDetail)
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
		parseFloat(r.PostFormValue("amount")), r.PostFormValue("payment"),
		r.PostFormValue("plan"), atoi(r.PostFormValue("group_id")))
	if err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OK(w, order)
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
	order, err := h.svc.Order(r.Context(), id, r.URL.Query().Get("order_no"))
	if err != nil {
		transport.Fail(w, accountErrCode(err))
		return
	}
	transport.OK(w, order)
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
	transport.OK(w, map[string]any{
		"card_type": kind, "card_value": value, "expires_at": expires.Format("2006-01-02 15:04:05"),
	})
}

func (h *Account) applyWithdraw(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	wid, err := h.svc.ApplyWithdraw(r.Context(), mysql.WithdrawRow{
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
	transport.OK(w, map[string]any{"id": wid})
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
