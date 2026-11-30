package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strings"

	assistantapp "github.com/RemotePinee/starveil-server/internal/assistant/app"
	"github.com/RemotePinee/starveil-server/internal/assistant/llmconfig"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/domain/home"
	"github.com/RemotePinee/starveil-server/internal/platform/admin"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminHome 是后台首页编排的 HTTP 处理器。
type AdminHome struct {
	svc       *service.AdminHomeService
	assistant *assistantapp.Service
	llm       *llmconfig.Resolver
	audit     func(context.Context, admin.AuditEntry) error
}

// NewAdminHome 构造处理器。
func NewAdminHome(svc *service.AdminHomeService) *AdminHome { return &AdminHome{svc: svc} }

// SetAssistant 注入后台模型服务；nil 时接口回"未启用"。
func (h *AdminHome) SetAssistant(svc *assistantapp.Service) { h.assistant = svc }

// SetAssistantLLM 注入模型配置解析器：设置列表脱敏、保存加密与生效都靠它。
func (h *AdminHome) SetAssistantLLM(r *llmconfig.Resolver) { h.llm = r }

// SetAudit 注入审计写入口；记录键名，不含值。
func (h *AdminHome) SetAudit(fn func(context.Context, admin.AuditEntry) error) { h.audit = fn }

// bannerIn 是后台提交的轮播载荷（字段与前端表单一一对应）。
type bannerIn struct {
	ID         int    `json:"id"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	Pic        string `json:"pic"`
	VodID      int    `json:"vod_id"`
	URL        string `json:"url"`
	Style      string `json:"style"`
	CategoryID int    `json:"category_id"`
	Sort       int    `json:"sort"`
	Status     string `json:"status"`
}

type blockIn struct {
	ID         int    `json:"id"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	Layout     string `json:"layout"`
	Slot       string `json:"slot"`
	CategoryID int    `json:"category_id"`
	Sort       int    `json:"sort"`
	Status     string `json:"status"`
	VodIDs     []int  `json:"vod_ids"`
}

type linkIn struct {
	ID         int    `json:"id"`
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	Bg         string `json:"bg"`
	Icon       string `json:"icon"`
	TargetType string `json:"target_type"`
	TargetID   int    `json:"target_id"`
	URL        string `json:"url"`
	CategoryID int    `json:"category_id"`
	Sort       int    `json:"sort"`
	Status     string `json:"status"`
}

func (h *AdminHome) ListBanners(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Banners(r.Context())
	if err != nil {
		failInternal(w, r, "后台轮播列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": rows})
}

// SaveBanner 保存轮播（id=0 为新增）。
//
//nolint:dupl // 与 SaveBlock/SaveLink 只是载荷类型不同；泛型化会牺牲 handler 的直观性
func (h *AdminHome) SaveBanner(w http.ResponseWriter, r *http.Request) {
	var in bannerIn
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveBanner(r.Context(), mysql.BannerRow{
		ID: in.ID, Title: in.Title, Subtitle: in.Subtitle, Pic: in.Pic, VodID: in.VodID,
		URL: in.URL, Style: in.Style, CategoryID: in.CategoryID, Sort: in.Sort, Status: in.Status,
	})
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

func (h *AdminHome) DeleteBanner(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteBanner(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

func (h *AdminHome) ListBlocks(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Blocks(r.Context())
	if err != nil {
		failInternal(w, r, "后台专区列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": rows})
}

// SaveBlock 保存专区（id=0 为新增，vod_ids 非空时同步顺序）。
//
//nolint:dupl // 同上：三个 Save 的差异在载荷类型与字段映射
func (h *AdminHome) SaveBlock(w http.ResponseWriter, r *http.Request) {
	var in blockIn
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveBlock(r.Context(), mysql.BlockRow{
		ID: in.ID, Title: in.Title, Subtitle: in.Subtitle, Layout: in.Layout,
		Slot: home.Slot(in.Slot), CategoryID: in.CategoryID, Sort: in.Sort,
		Status: in.Status, VodIDs: in.VodIDs,
	})
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

func (h *AdminHome) DeleteBlock(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteBlock(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

func (h *AdminHome) ListLinks(w http.ResponseWriter, r *http.Request) {
	rows, err := h.svc.Links(r.Context())
	if err != nil {
		failInternal(w, r, "后台入口列表失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": rows})
}

// SaveLink 保存快捷入口（id=0 为新增）。
//
//nolint:dupl // 与 SaveBanner/SaveBlock 的差异只有载荷类型与字段映射
func (h *AdminHome) SaveLink(w http.ResponseWriter, r *http.Request) {
	var in linkIn
	if !decodeJSON(w, r, &in) {
		return
	}
	id, err := h.svc.SaveLink(r.Context(), mysql.LinkRow{
		ID: in.ID, Title: in.Title, Subtitle: in.Subtitle, Bg: in.Bg, Icon: in.Icon,
		TargetType: in.TargetType, TargetID: in.TargetID, URL: in.URL,
		CategoryID: in.CategoryID, Sort: in.Sort, Status: in.Status,
	})
	if err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OK(w, map[string]int{"id": id})
}

func (h *AdminHome) DeleteLink(w http.ResponseWriter, r *http.Request, id int) {
	if err := h.svc.DeleteLink(r.Context(), id); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ListSettings 返回全部配置键值，前端按分组渲染。
// assistant.llm.api_key 整行过滤：密钥只走 /assistant/llm-key，不进批量接口。
func (h *AdminHome) ListSettings(w http.ResponseWriter, r *http.Request) {
	pairs, err := h.svc.Settings(r.Context())
	if err != nil {
		failInternal(w, r, "后台配置列表失败", err)
		return
	}
	out := make([]mysql.SettingPair, 0, len(pairs))
	for _, p := range pairs {
		if p.Key == llmconfig.KeyAPIKey {
			continue
		}
		out = append(out, p)
	}
	transport.OK(w, map[string]any{"list": out})
}

// SaveSettings 批量保存普通配置；密钥必须走单独的 /assistant/llm-key。
func (h *AdminHome) SaveSettings(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Items map[string]string `json:"items"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if _, ok := in.Items[llmconfig.KeyAPIKey]; ok {
		transport.FailMsg(w, apierr.ParamInvalid, "模型密钥请使用 /admin/api/assistant/llm-key")
		return
	}
	if base := strings.TrimSpace(in.Items[llmconfig.KeyBaseURL]); base != "" {
		if u, err := url.Parse(base); err != nil || u.Scheme != "https" || u.Host == "" {
			transport.FailMsg(w, apierr.ParamInvalid, "模型地址必须是公网 HTTPS")
			return
		}
	}
	if err := h.svc.SaveSettings(r.Context(), in.Items); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	if h.llm != nil {
		h.llm.Invalidate()
	}
	h.auditSettingKeys(r, in.Items)
	transport.OKMsg(w, "已保存", map[string]int{"updated": len(in.Items)})
}

// GetLLMKey 只回配置状态与掩码，绝不回明文/密文。
func (h *AdminHome) GetLLMKey(w http.ResponseWriter, r *http.Request) {
	enc, err := h.llmKeyCipher(r.Context())
	if err != nil {
		failInternal(w, r, "读取模型密钥状态失败", err)
		return
	}
	out := map[string]any{"configured": enc != "", "masked": ""}
	if enc != "" {
		out["masked"] = "****"
		if h.llm != nil && h.llm.Secret() != nil {
			if plain, derr := h.llm.Secret().Decrypt(enc); derr == nil {
				out["masked"] = llmconfig.Mask(plain)
			} else {
				applog.From(r.Context()).Warn("助手模型密钥解密失败", "err", derr.Error())
			}
		}
	}
	transport.OK(w, out)
}

// SaveLLMKey 写密钥：api_key 空/省略=不改，clear=true 清除；落库前 AES-GCM 加密。
func (h *AdminHome) SaveLLMKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		APIKey string `json:"api_key"`
		Clear  bool   `json:"clear"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	updates := map[string]string{}
	switch {
	case in.Clear:
		updates[llmconfig.KeyAPIKey] = ""
	case strings.TrimSpace(in.APIKey) != "":
		if h.llm == nil || h.llm.Secret() == nil {
			transport.FailMsg(w, apierr.ParamInvalid, "未配置 ASSISTANT_SECRET_KEY，无法保存模型密钥")
			return
		}
		enc, err := h.llm.Secret().Encrypt(in.APIKey)
		if err != nil {
			failInternal(w, r, "模型密钥加密失败", err)
			return
		}
		updates[llmconfig.KeyAPIKey] = enc
	default:
		transport.OKMsg(w, "未修改", map[string]int{"updated": 0})
		return
	}
	if err := h.svc.SaveSettings(r.Context(), updates); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	if h.llm != nil {
		h.llm.Invalidate()
	}
	h.auditSettingKeys(r, updates)
	transport.OKMsg(w, "已保存", map[string]int{"updated": 1})
}

// llmKeyCipher 读当前 api_key 密文；键不存在返回空串。
func (h *AdminHome) llmKeyCipher(ctx context.Context) (string, error) {
	pairs, err := h.svc.Settings(ctx)
	if err != nil {
		return "", err
	}
	for _, p := range pairs {
		if p.Key == llmconfig.KeyAPIKey {
			return p.Value, nil
		}
	}
	return "", nil
}

// auditSettingKeys 记录 actor + 键名；detail 不含值。
func (h *AdminHome) auditSettingKeys(r *http.Request, items map[string]string) {
	if h.audit == nil {
		return
	}
	keys := make([]string, 0, len(items))
	for k := range items {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		_ = h.audit(r.Context(), admin.AuditEntry{
			AdminID: int(adminIDFrom(r)), Action: "settings.assistant_llm", Target: k,
			Result: "ok", IP: clientIP(r), UserAgent: r.UserAgent(),
		})
	}
}

// AssistantChat 是后台模型问答：JSON 同步返回，不限次，caller=admin 计量。
func (h *AdminHome) AssistantChat(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Message string `json:"message"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if h.assistant == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "后台模型未启用")
		return
	}
	ans, err := h.assistant.AdminAnswer(r.Context(), assistantapp.AdminInput{
		AdminID: adminIDFrom(r), RequestID: transport.RequestIDFrom(r.Context()), Message: in.Message,
	})
	if errors.Is(err, assistantapp.ErrAdminDisabled) {
		transport.FailMsg(w, apierr.ParamInvalid, "后台模型未启用")
		return
	}
	if errors.Is(err, assistantapp.ErrInvalidInput) {
		transport.FailMsg(w, apierr.ParamInvalid, "请输入 1-1000 字的问题")
		return
	}
	if err != nil {
		failInternal(w, r, "后台模型调用失败", err)
		return
	}
	transport.OK(w, map[string]any{
		"answer": ans.Text,
		"usage": map[string]int{
			"input_tokens": ans.InputTokens, "output_tokens": ans.OutputTokens,
		},
	})
}

// decodeJSON 统一解析并限制体积；失败时已经写过响应，返回 false。
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(dst); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "请求体不是合法 JSON")
		return false
	}
	return true
}

func failInternal(w http.ResponseWriter, r *http.Request, msg string, err error) {
	applog.From(r.Context()).Error(msg, "err", err.Error())
	transport.Fail(w, apierr.Internal)
}
