package handlers

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/admin"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminRefund 是后台退款处理器。
//
// 三个入口对应退款流程的三段，缺一不可：
//   - 列表：运营要能看到"哪些单挂在 processing 等人手动退"；
//   - 发起：优先走平台退款，平台不支持时把单挂起来；
//   - 确认：标准版只能手动退款，所以这个入口是主路径，不是兜底。
//
// 路由行由装配方加（refunds / refunds/request / refunds/confirm），
// 这里只保证方法签名是 AdminHandler 需要的
// func(http.ResponseWriter, *http.Request)。
type AdminRefund struct {
	svc *service.RefundService
	// auth 用来把退款单上的 operator 落到具体管理员。
	// 可为 nil（脚本装配 / 单测）：此时 operator 留空，审计仍由路由层记 admin_id。
	auth *admin.Auth
}

// NewAdminRefund 构造处理器。
func NewAdminRefund(svc *service.RefundService, auth *admin.Auth) *AdminRefund {
	return &AdminRefund{svc: svc, auth: auth}
}

// ListRefunds 分页查退款单：GET refunds?status=&page=&limit=。
func (h *AdminRefund) ListRefunds(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, total, err := h.svc.ListRefunds(r.Context(), q.Get("status"),
		atoi(q.Get("page")), atoi(q.Get("limit")))
	if err != nil {
		h.fail(w, r, "后台退款查询失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list, "total": total})
}

// RequestRefund 发起退款：{order_no, reason}。
//
// 平台不支持线上退款时仍然回 200：这不是失败，而是流程进入了"人工退款"分支。
// 回包里必须带 refund_no——运营要靠它回来点确认，前端也要靠它展示待办。
//
// 平台**已受理**但本地落账失败时回 409（不是 500）：钱已经离开平台，
// 参数没错、服务也没崩，只是账没落上。回包带 refund_no + status，
// 前端靠它们把这一行摆回"可确认"，运营才知道拿哪个单号去商户后台核对。
func (h *AdminRefund) RequestRefund(w http.ResponseWriter, r *http.Request) {
	var in struct {
		OrderNo string `json:"order_no"`
		Reason  string `json:"reason"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	res, err := h.svc.RequestRefund(r.Context(), service.RefundRequest{
		OrderNo: in.OrderNo, Reason: in.Reason, Operator: h.operator(r),
	})
	if settleFailedReply(w, res, err) {
		return
	}
	if errors.Is(err, service.ErrRefundManual) {
		transport.OKMsg(w, "需在商户后台手动退款后确认", map[string]any{
			"refund_no": res.RefundNo, "status": res.Status,
		})
		return
	}
	if err != nil {
		h.fail(w, r, "发起退款失败", err)
		return
	}
	transport.OKMsg(w, "已退款", map[string]any{
		"refund_no": res.RefundNo, "status": res.Status,
	})
}

// settleFailedReply 处理"平台已受理、本地落账失败"：回 409 + 单号，而不是 500。
//
// 409 而不是 500：参数没错、服务也没崩，是本地账没落上。客户端该做的是拿着
// refund_no 去商户后台核对流水后重新确认，所以回包必须同时带 refund_no 与
// status——否则前端只剩一句"发起退款失败"，这张单在列表里也没有可点的按钮
// （确认按钮只给可确认的状态），等于把这个入口整个丢掉。
func settleFailedReply(w http.ResponseWriter, res service.RefundResult, err error) bool {
	if !errors.Is(err, service.ErrRefundSettleFailed) {
		return false
	}
	transport.WriteJSON(w, http.StatusConflict, transport.Envelope{
		Code: int(apierr.Conflict),
		Msg:  "平台已受理但本地未落账，请核对平台流水后确认",
		Data: map[string]any{
			"refund_no": res.RefundNo, "status": res.Status, "reason": res.PlatformMsg,
		},
	})
	return true
}

// ConfirmRefund 人工确认退款已完成：{refund_no, platform_trade_no}。
//
// 确认之后才回退权益：钱先退、权益后扣，顺序反过来会在退款失败时
// 让用户白白丢掉会员时长，而平台侧的钱一分没动。
//
// platform_trade_no 是运营在商户后台核对到的平台流水号。可选但强烈建议：
// 停在 requested 的单**必须**带（那是"我看过平台流水"的唯一凭据），
// processing 的单可以不带——那种状态说明平台已经受理过。
func (h *AdminRefund) ConfirmRefund(w http.ResponseWriter, r *http.Request) {
	var in struct {
		RefundNo        string `json:"refund_no"`
		PlatformTradeNo string `json:"platform_trade_no"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	out, err := h.svc.ConfirmRefund(r.Context(), in.RefundNo, h.operator(r), in.PlatformTradeNo)
	if err != nil {
		h.fail(w, r, "确认退款失败", err)
		return
	}
	msg := "已确认退款"
	if out.Already {
		// 重复确认是幂等的：不报错，也不重复扣权益。
		msg = "该退款单已确认过"
	}
	transport.OKMsg(w, msg, map[string]any{
		"refund_no": out.RefundNo, "status": out.Status, "revoked_days": out.Days,
	})
}

// fail 分流后台两类错误。
//
// 参数类（InvalidInput）与"平台拒绝退款"的文案要原样给运营看——它们是
// 下一步操作的依据；其余（SQL、网络）统一 500 + 日志，别把内网信息发到浏览器。
func (h *AdminRefund) fail(w http.ResponseWriter, r *http.Request, msg string, err error) {
	var invalid service.InvalidInput
	if errors.As(err, &invalid) {
		transport.FailMsg(w, apierr.ParamInvalid, invalid.Error())
		return
	}
	if errors.Is(err, service.ErrRefundFailed) {
		transport.FailMsg(w, apierr.ParamInvalid, strings.TrimPrefix(err.Error(), "service: "))
		return
	}
	failInternal(w, r, msg, err)
}

// operator 返回后台操作人标识（admin:<id>）。
//
// 用会话 id 而不是用户名：id 稳定、不会因为改名漂移，且后台审计表里
// 记的也是 id，两边能对上。取不到会话时留空——退款单不因为没有归属就建不出来。
func (h *AdminRefund) operator(r *http.Request) string {
	if h.auth == nil {
		return ""
	}
	id, err := h.auth.SessionAdminID(r.Context(), sessionToken(r))
	if err != nil || id <= 0 {
		return ""
	}
	return "admin:" + strconv.Itoa(id)
}
