package handlers

import (
	"errors"
	"net/http"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/domain/payment"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// 充值/提现提示与分享信息。

// RegisterPayInfo 挂载支付提示类接口。
func (h *Account) RegisterPayInfo(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.user", "pay", h.payInfo)
	d.Handle(http.MethodGet, "v1.user", "payTip", h.payTip)
	d.Handle(http.MethodGet, "v1.user", "goldTip", h.goldTip)
	d.Handle(http.MethodGet, "v1.user", "shareInfo", h.shareInfo)
}

// paySubject 是收银台上的商品名，与旧插件 UserController::getPay 传的一致。
const paySubject = "会员开通"

// CashierRequest 是拼收银台地址的全部输入。
//
// 单独一个结构体而不是一长串参数：商户参数一个都不能从请求里取，
// 字段全列出来才看得见"哪些值有资格参与签名"。
type CashierRequest struct {
	PID       string
	Key       string
	API       string
	NotifyURL string
	ReturnURL string
	SiteName  string
	OrderNo   string
	PayType   string
	Subject   string
	Cents     int64
}

// CashierURL 按易支付 submit.php 的参数集拼出 302 目标。
//
// 导出是为了让契约快照用同一个构造函数生成期望值：参数名、编码顺序、签名串
// 任一改动都会让快照变红，而不是悄悄换了一个收银台地址。
func CashierURL(req CashierRequest) string {
	form := payment.SubmitForm(req.PID, req.PayType, req.OrderNo, req.NotifyURL,
		req.ReturnURL, req.Subject, req.Cents, req.Key)
	return submitEndpoint(req.API) + "?" + form.Encode()
}

// submitEndpoint 把「接口根」补成网关提交脚本地址。
//
// EPAY_API 填的是根（https://pay.example.com/），易支付的提交脚本固定叫 submit.php
// （与旧插件 Support\MacPay::submitUrl、macCMS 核心 Epay.php 的拼法一致）。
// 已经指到具体脚本（以 .php 结尾）的不再重复拼，否则会打到 404。
func submitEndpoint(apiURL string) string {
	u := strings.TrimSpace(apiURL)
	if u == "" {
		return ""
	}
	if strings.HasSuffix(strings.ToLower(u), ".php") {
		return u
	}
	return strings.TrimRight(u, "/") + "/submit.php"
}

// effectivePayConfig 返回本次下单使用的商户配置。
//
// 回调基地址的优先级：后台手动设置 > 本次请求的部署地址 > 环境变量。
// 默认取请求 Host 是因为"路径固定、域名随部署变"，读当下入口就不会出现
// 换了域名忘了改配置；后台保留手动覆盖用于纠正反代没传头之类的场景。
func (h *Account) effectivePayConfig(r *http.Request) service.PaymentConfig {
	base, err := h.svc.Setting(r.Context(), service.PayNotifyBaseKey, "")
	if err == nil {
		if normalized, nerr := service.NormalizeNotifyBase(base); nerr == nil && normalized != "" {
			return h.payCfg.WithNotifyBase(normalized)
		}
	}
	return h.payCfg.WithNotifyBase(requestBaseURL(r))
}

// cashierTarget 校验商户参数并拼出 302 目标；返回空串 + 文案表示不能跳转。
//
// NotifyURL 必须非空：易支付对空值直接跳过签名，收银台照样能收钱，但支付结果
// 一个回调都收不到——用户付了钱、会员不开，是这套流程里最贵的一种故障。
// 宁可当场告诉运营"回调地址没配"，也不要把他送去一个收不了款的页面。
func cashierTarget(cfg service.PaymentConfig, orderNo, payType string, cents int64) (string, string) {
	if !cfg.Enabled() {
		return "", "支付通道未配置"
	}
	if strings.TrimSpace(cfg.NotifyURL) == "" {
		return "", "支付回调地址未配置（EPAY_NOTIFY_URL）：这笔钱收不到到账通知，请联系技术补上再发起支付"
	}
	return CashierURL(CashierRequest{
		PID: cfg.PID, Key: cfg.Key, API: cfg.API, NotifyURL: cfg.NotifyURL,
		ReturnURL: cfg.ReturnURL, SiteName: cfg.SiteName,
		OrderNo: orderNo, PayType: payType, Subject: paySubject, Cents: cents,
	}), ""
}

// payInfo 是 v1.user/pay：**302 跳收银台，不是 JSON**。
//
// 客户端把本接口的 URL 直接交给系统浏览器（见 ApiPaths.PAY 的注释），浏览器里没有
// App 的 cookie，所以这里不校验登录态，凭随机单号定位订单。金额、渠道、状态全部以
// 库里那条订单为准，请求参数只用来定位——否则改一个 query 就能一块钱买年费。
// 缺参数或订单不存在时回 400 JSON（浏览器里就是一段错误文案），不做重定向。
func (h *Account) payInfo(w http.ResponseWriter, r *http.Request) {
	orderCode := strings.TrimSpace(r.URL.Query().Get("order_code"))
	if orderCode == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "缺少订单号")
		return
	}
	order, err := h.svc.PayOrder(r.Context(), orderCode)
	if errors.Is(err, service.ErrOrderNotFound) {
		transport.FailMsg(w, apierr.ParamInvalid, "订单不存在")
		return
	}
	if err != nil {
		failInternal(w, r, "订单查询失败", err)
		return
	}
	if order.Status != "pending" {
		transport.FailMsg(w, apierr.ParamInvalid, "订单已支付或已关闭")
		return
	}
	target, why := cashierTarget(h.effectivePayConfig(r), order.OrderNo, order.Payment, order.AmountCents)
	if why != "" {
		transport.FailMsg(w, apierr.ParamInvalid, why)
		return
	}
	http.Redirect(w, r, target, http.StatusFound)
}

// payTip 的提示文案在响应壳的 msg 上，data 只有 url：客户端两个都读。
func (h *Account) payTip(w http.ResponseWriter, r *http.Request) {
	tip, err := h.svc.PayTip(r.Context())
	if err != nil {
		failInternal(w, r, "充值提示查询失败", err)
		return
	}
	transport.OKMsg(w, anyString(tip["msg"]), dto.PayTipResp{URL: anyString(tip["url"])})
}

// goldTip 出的是**中文散文**：客户端正则从 msg 抠"最低提现N元"、
// 从 info 抠"可提现金额N元"，抠不到只降级成 0，不算错误。
func (h *Account) goldTip(w http.ResponseWriter, r *http.Request) {
	tip, err := h.svc.GoldTip(r.Context())
	if err != nil {
		failInternal(w, r, "提现说明查询失败", err)
		return
	}
	transport.OK(w, dto.GoldTipResp{
		Msg:  "最低提现" + anyString(tip["min_yuan"]) + "元",
		Info: "提现比例" + anyString(tip["gold_per_yuan"]) + "金币=1元",
	})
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
	// 只有网址是后台可配的；标题/描述/logo 客户端留空时用本地文案
	transport.OK(w, dto.ShareInfoResp{ShareURL: anyString(info["share_url"])})
}
