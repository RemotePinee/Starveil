package handlers

import (
	"errors"
	"net/http"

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
