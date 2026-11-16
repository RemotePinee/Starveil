package handlers

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/domain/payment"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// 充值/提现提示、分享信息与"积分升级会员"的第二个入口。

// RegisterPayInfo 挂载支付提示类接口。
func (h *Account) RegisterPayInfo(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.user", "pay", h.payInfo)
	d.Handle(http.MethodGet, "v1.user", "payTip", h.payTip)
	d.Handle(http.MethodGet, "v1.user", "goldTip", h.goldTip)
	d.Handle(http.MethodGet, "v1.user", "shareInfo", h.shareInfo)
	// buypopedom 与 group 同义（都是积分升级会员），但客户端对 data 的声明不同：
	// group 是 GroupUpgradeDto 对象，buypopedom 是裸字符串，所以必须两个处理器。
	d.Handle(http.MethodPost, "v1.user", "buypopedom", h.buyPopedom)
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

// epayEnv 是易支付的商户参数，键名与 internal/platform/config 的 EPAY_* 逐字一致。
type epayEnv struct {
	PID       string
	Key       string
	API       string
	NotifyURL string
	ReturnURL string
	SiteName  string
}

// loadEpayEnv 读商户参数。
//
// 为什么不走 service.PaymentService：那条链路只服务回调与查单（handlers.Payment），
// 装配在 cmd/api/main.go 里，客户端 handler 拿不到；两边读同一组环境变量，
// 键名与默认值要改就一起改（config.Config 里有同一份）。
func loadEpayEnv() epayEnv {
	site := os.Getenv("EPAY_SITENAME")
	if site == "" {
		site = "Starveil"
	}
	return epayEnv{
		PID:       os.Getenv("EPAY_PID"),
		Key:       os.Getenv("EPAY_KEY"),
		API:       os.Getenv("EPAY_API"),
		NotifyURL: os.Getenv("EPAY_NOTIFY_URL"),
		ReturnURL: os.Getenv("EPAY_RETURN_URL"),
		SiteName:  site,
	}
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
	cfg := loadEpayEnv()
	if cfg.PID == "" || cfg.Key == "" || cfg.API == "" {
		transport.FailMsg(w, apierr.ParamInvalid, "支付通道未配置")
		return
	}
	target := CashierURL(CashierRequest{
		PID: cfg.PID, Key: cfg.Key, API: cfg.API, NotifyURL: cfg.NotifyURL,
		ReturnURL: cfg.ReturnURL, SiteName: cfg.SiteName,
		OrderNo: order.OrderNo, PayType: order.Payment, Subject: paySubject, Cents: order.AmountCents,
	})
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

// buyPopedom 是 v1.user/buypopedom：与 v1.user/group 同一业务，
// 但客户端声明 data 为**字符串**（旧 BaseResult<String>），出对象会解析失败。
func (h *Account) buyPopedom(w http.ResponseWriter, r *http.Request) {
	id, ok := h.currentAccount(w, r)
	if !ok {
		return
	}
	_ = r.ParseForm()
	if _, _, err := h.svc.UpgradeGroup(r.Context(), id, atoi(r.PostFormValue("group_id"))); err != nil {
		code := accountErrCode(err)
		if errors.Is(err, service.ErrInsufficientPoints) {
			code = apierr.ParamInvalid
		}
		transport.Fail(w, code)
		return
	}
	transport.OK(w, "开通成功")
}
