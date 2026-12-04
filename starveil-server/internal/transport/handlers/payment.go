package handlers

import (
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"net/url"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// Payment 是易支付回调入口。
//
// 约定：无论发生什么，HTTP 状态都返回 200，正文只回 "success" 或 "fail"。
// 平台按正文判断是否重试；把业务异常映射成 500 会让平台无休止重试。
type Payment struct {
	svc *service.PaymentService
}

// NewPayment 构造处理器。
func NewPayment(svc *service.PaymentService) *Payment { return &Payment{svc: svc} }

// Register 挂载回调路由（GET 与 POST 都要接：部分平台用 GET 跳转带参数）。
func (h *Payment) Register(d *transport.Dispatcher) {
	d.Handle(http.MethodGet, "v1.Payment", "notify", h.notify)
	d.Handle(http.MethodPost, "v1.Payment", "notify", h.notify)
	// 支付完成后浏览器回跳页：只做提示，不做业务判断（业务以回调+查单为准）
	d.Handle(http.MethodGet, "v1.Payment", "return", h.paymentReturn)
}

func (h *Payment) paymentReturn(w http.ResponseWriter, r *http.Request) {
	orderCode := strings.TrimSpace(r.URL.Query().Get("out_trade_no"))
	if orderCode == "" {
		orderCode = strings.TrimSpace(r.URL.Query().Get("order_code"))
	}
	deepLink := "starveil://pay/return"
	if orderCode != "" {
		deepLink += "?order_code=" + url.QueryEscape(orderCode)
	}
	jsTarget, _ := json.Marshal(deepLink)
	escapedHref := html.EscapeString(deepLink)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>支付完成</title>
<body style="font-family:system-ui;background:#101015;color:#eceaf0;display:grid;place-items:center;height:100vh;margin:0">
<div style="text-align:center;padding:24px"><h1 style="font-size:20px;margin:0 0 8px">支付已完成</h1>
<p style="color:#9d9aa8;margin:0 0 20px">正在返回 Starveil App，若未自动跳转请点击下方按钮</p>
<a href="` + escapedHref + `" style="display:inline-block;padding:10px 20px;border-radius:8px;background:#25cee8;color:#111216;text-decoration:none;font-weight:600">返回 Starveil App</a></div>
<script>setTimeout(function(){window.location.href=` + string(jsTarget) + `;},120);</script>`))
}

func (h *Payment) notify(w http.ResponseWriter, r *http.Request) {
	_ = r.ParseForm()
	raw := r.Form
	if len(raw) == 0 {
		raw = r.URL.Query()
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if err := h.svc.Notify(r.Context(), raw); err != nil {
		if errors.Is(err, service.ErrPayRejected) || errors.Is(err, service.ErrPayNotConfigured) {
			_, _ = w.Write([]byte("fail"))
			return
		}
		_, _ = w.Write([]byte("fail"))
		return
	}
	_, _ = w.Write([]byte("success"))
}
