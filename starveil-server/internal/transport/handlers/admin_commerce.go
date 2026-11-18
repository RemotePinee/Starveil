package handlers

import (
	"encoding/csv"
	"fmt"
	"net/http"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminCommerce 是卡密与支付渠道的后台处理器。
type AdminCommerce struct {
	svc *service.AdminCommerceService
	// pay 只用来读配置里的回调地址；渠道增删改仍走 svc。
	pay *service.PaymentService
}

// NewAdminCommerce 构造处理器。
func NewAdminCommerce(svc *service.AdminCommerceService, pay *service.PaymentService) *AdminCommerce {
	return &AdminCommerce{svc: svc, pay: pay}
}

// PayNotify 返回支付回调地址的当前口径：后台设置优先，环境变量兜底。
//
// 回调地址是运行期配置，不是发版内容：换域名、切生产、临时换公网入口都应在这里改，
// 不该让运营去服务器上编辑 .env 再重启。
func (h *AdminCommerce) PayNotify(w http.ResponseWriter, r *http.Request) {
	h.respondPayNotify(w, r, "", false)
}

// SavePayNotify 保存回调基地址：{base}，只填到域名（或直接粘完整回调地址）。
func (h *AdminCommerce) SavePayNotify(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Base string `json:"base"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	base, err := h.svc.SavePayNotify(r.Context(), in.Base)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	// fromSave=true：回包按刚保存的值算，不再回读库（清空时尤其重要）
	h.respondPayNotify(w, r, base, true)
}

// respondPayNotify 统一回包：手动基地址、自动识别到的地址、生效地址、通道是否可用。
//
// 字段刻意分开：`base` 是运营手填的值（空表示跟随部署），`detected` 是这次请求
// 实际打到的主机。两者混成一个字段的话，清空后无法区分"自动"和"手动填了同值"。
func (h *AdminCommerce) respondPayNotify(w http.ResponseWriter, r *http.Request, base string, fromSave bool) {
	detected := requestBaseURL(r)
	if h.pay == nil {
		transport.OK(w, map[string]any{
			"enabled": false, "base": base, "detected": detected, "source": "auto",
			"notify_url": "", "return_url": "",
		})
		return
	}
	if base == "" && !fromSave {
		stored, err := h.svc.PayNotifySetting(r.Context())
		if err != nil {
			failInternal(w, r, "读取支付回调配置失败", err)
			return
		}
		base = stored
	}
	effective := base
	source := "setting"
	if effective == "" {
		source = "auto"
		effective = detected
		if effective == "" {
			// 极端情况（HTTP/1.0 无 Host）：退回环境变量，至少不是空地址
			effective, _ = service.NormalizeNotifyBase(h.pay.Config().NotifyURL)
		}
	}
	cfg := h.pay.Config().WithNotifyBase(effective)
	transport.OK(w, map[string]any{
		"enabled":    h.pay.Config().Enabled(),
		"base":       base,
		"detected":   detected,
		"source":     source,
		"notify_url": cfg.NotifyURL,
		"return_url": cfg.ReturnURL,
	})
}

// ListCards 返回卡密列表。
func (h *AdminCommerce) ListCards(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Cards(r.Context(), r.URL.Query().Get("status"), atoi(r.URL.Query().Get("limit")))
	if err != nil {
		failInternal(w, r, "卡密列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// GenerateCards 批量生成卡密：{count, card_type, card_money, card_points, card_value}。
func (h *AdminCommerce) GenerateCards(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Count  int     `json:"count"`
		Type   string  `json:"card_type"`
		Money  float64 `json:"card_money"`
		Points int     `json:"card_points"`
		Days   int     `json:"card_value"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	made, err := h.svc.GenerateCards(r.Context(), in.Count, in.Type, in.Money, in.Points, in.Days)
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已生成", map[string]int{"count": made})
}

// SetCardStatus 停用/启用：{id, sale_status}。
func (h *AdminCommerce) SetCardStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID   int64 `json:"id"`
		Sale int   `json:"sale_status"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.SetCardStatus(r.Context(), in.ID, in.Sale); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已更新", nil)
}

// DeleteCard 删除未使用卡密。
func (h *AdminCommerce) DeleteCard(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteCard(r.Context(), int64(id)); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// VoidCard 作废未使用的卡密：{id}。
func (h *AdminCommerce) VoidCard(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID int64 `json:"id"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := h.svc.VoidCard(r.Context(), in.ID); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已作废", nil)
}

// ListPayChannels 返回支付渠道。
func (h *AdminCommerce) ListPayChannels(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.PayChannels(r.Context())
	if err != nil {
		failInternal(w, r, "支付渠道列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// payChannelIn 是支付渠道保存入参：只含后台表单能写的字段。
//
// 行上的 has_key 是"库里已有密钥"的只读标记，由列表回填；让它跟着请求走
// 等于把内部状态交给前端定义。不解码 mysql.PayChannelRow 也是同一道理：
// 仓库行以后再加列，后台不会自动多出一个可写字段。
type payChannelIn struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	// Icon 是渠道图标 URL（后台图库上传的站内路径或外链），空表示客户端用内置图标。
	Icon     string                 `json:"icon"`
	Provider string                 `json:"provider"`
	Driver   string                 `json:"driver"`
	Config   mysql.PayChannelConfig `json:"config"`
	Sort     int                    `json:"sort"`
	Status   string                 `json:"status"`
}

// row 转成仓库行；has_key 保持零值，密钥沿用逻辑由仓库按库里那份处理。
func (in payChannelIn) row() mysql.PayChannelRow {
	return mysql.PayChannelRow{
		ID: in.ID, Code: in.Code, Name: in.Name, Icon: in.Icon, Provider: in.Provider,
		Driver: in.Driver, Config: in.Config, Sort: in.Sort, Status: in.Status,
	}
}

// SavePayChannel 新增或更新支付渠道。
func (h *AdminCommerce) SavePayChannel(w http.ResponseWriter, r *http.Request) {
	var in payChannelIn
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SavePayChannel(r.Context(), in.row())
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

// DeletePayChannel 删除支付渠道。
func (h *AdminCommerce) DeletePayChannel(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeletePayChannel(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ExportCards 导出卡密 CSV（Excel 友好：带 BOM、CRLF 行尾）。
func (h *AdminCommerce) ExportCards(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Cards(r.Context(), r.URL.Query().Get("status"), 500)
	if err != nil {
		failInternal(w, r, "导出卡密失败", err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename=cards-%s.csv", time.Now().Format("20060102")))

	// BOM 让 Excel 正确识别 UTF-8 中文
	_, _ = w.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"卡号", "密码", "类型", "面值", "积分", "状态", "使用人", "创建时间"})
	for _, c := range list {
		usedBy := ""
		if c.UsedBy > 0 {
			usedBy = fmt.Sprintf("%d", c.UsedBy)
		}
		_ = cw.Write([]string{
			c.CardNo, c.CardPwd, c.Type, fmt.Sprintf("%d", c.Value),
			fmt.Sprintf("%d", c.Points), c.Status, usedBy, c.AddTime,
		})
	}
	cw.Flush()
}
