package handlers

import (
	"net/http"

	"github.com/RemotePinee/starveil-server/internal/transport"
)

// 充值/提现提示与分享信息（客户端 PayDto / ShareDto）。

// RegisterPayInfo 挂载支付提示类接口。
func (h *Account) RegisterPayInfo(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.user", "pay", h.payInfo)
	d.Handle(http.MethodGet, "v1.user", "payTip", h.payTip)
	d.Handle(http.MethodGet, "v1.user", "goldTip", h.goldTip)
	d.Handle(http.MethodGet, "v1.user", "shareInfo", h.shareInfo)
	// buypopedom 与 group 同义：都是积分升级会员
	d.Handle(http.MethodPost, "v1.user", "buypopedom", h.upgradeGroup)
}

func (h *Account) payInfo(w http.ResponseWriter, r *http.Request) {
	info, err := h.svc.PayInfo(r.Context())
	if err != nil {
		failInternal(w, r, "支付信息查询失败", err)
		return
	}
	transport.OK(w, info)
}

func (h *Account) payTip(w http.ResponseWriter, r *http.Request) {
	tip, err := h.svc.PayTip(r.Context())
	if err != nil {
		failInternal(w, r, "充值提示查询失败", err)
		return
	}
	transport.OK(w, tip)
}

func (h *Account) goldTip(w http.ResponseWriter, r *http.Request) {
	tip, err := h.svc.GoldTip(r.Context())
	if err != nil {
		failInternal(w, r, "提现说明查询失败", err)
		return
	}
	transport.OK(w, tip)
}

func (h *Account) shareInfo(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	info, err := h.svc.ShareInfo(r.Context(), id)
	if err != nil {
		failInternal(w, r, "分享信息查询失败", err)
		return
	}
	transport.OK(w, info)
}
