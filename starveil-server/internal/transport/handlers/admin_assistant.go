package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	assistantapp "github.com/RemotePinee/starveil-server/internal/assistant/app"
	"github.com/RemotePinee/starveil-server/internal/assistant/llmconfig"
	"github.com/RemotePinee/starveil-server/internal/assistant/websearch"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

// AdminWishlistStore 存取后台未收录求片热榜。
type AdminWishlistStore interface {
	ListWishlist(ctx context.Context, status string, limit int) ([]mysql.AssistantWishlistRow, error)
	SetWishlistStatus(ctx context.Context, id int64, status string) error
	DeleteWishlist(ctx context.Context, id int64) error
	ClearWishlist(ctx context.Context, scope string) (int64, error)
}

// SetWishlistStore 注入未收录求片存储。
func (h *AdminHome) SetWishlistStore(w AdminWishlistStore) { h.wishlist = w }

// AssistantChat 是后台双模式问答：支持 kb（知识库）与 agent（工具诊断），支持多轮历史与 SSE。
func (h *AdminHome) AssistantChat(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Message string              `json:"message"`
		Mode    string              `json:"mode"`
		History []assistantapp.Turn `json:"history"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if h.assistant == nil {
		transport.FailMsg(w, apierr.ParamInvalid, "后台模型未启用")
		return
	}
	input := assistantapp.AdminInput{
		AdminID:   adminIDFrom(r),
		RequestID: transport.RequestIDFrom(r.Context()),
		Mode:      in.Mode,
		History:   in.History,
		Message:   in.Message,
	}
	if strings.Contains(r.Header.Get("Accept"), "text/event-stream") {
		h.assistantChatStream(w, r, input)
		return
	}
	ans, err := h.assistant.AdminAnswer(r.Context(), input)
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
		"mode":    ans.Mode,
		"answer":  ans.Text,
		"sources": ans.Sources,
		"usage": map[string]int{
			"input_tokens": ans.InputTokens, "output_tokens": ans.OutputTokens,
		},
	})
}

func (h *AdminHome) assistantChatStream(w http.ResponseWriter, r *http.Request, input assistantapp.AdminInput) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(55 * time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	send := func(event string, payload any) {
		b, _ := json.Marshal(payload)
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		if flusher != nil {
			flusher.Flush()
		}
	}
	ans, err := h.assistant.AdminAnswerStream(
		ctx,
		input,
		func(delta string) {
			send("delta", map[string]string{"text": delta})
		},
		func(step string) {
			send("status", map[string]string{"text": step})
		},
	)
	if err != nil {
		msg := "后台模型调用失败"
		if errors.Is(err, assistantapp.ErrAdminDisabled) {
			msg = "后台模型未启用"
		} else if errors.Is(err, assistantapp.ErrInvalidInput) {
			msg = "请输入 1-1000 字的问题"
		}
		send("error", map[string]string{"message": msg})
		return
	}
	send("done", map[string]any{
		"mode":    ans.Mode,
		"answer":  ans.Text,
		"sources": ans.Sources,
		"usage": map[string]int{
			"input_tokens": ans.InputTokens, "output_tokens": ans.OutputTokens,
		},
	})
}

// ListWishlist 返回 AI 助手沉淀的未收录求片热榜。
func (h *AdminHome) ListWishlist(w http.ResponseWriter, r *http.Request) {
	if h.wishlist == nil {
		transport.OK(w, map[string]any{"list": []any{}})
		return
	}
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	list, err := h.wishlist.ListWishlist(r.Context(), status, 30)
	if err != nil {
		failInternal(w, r, "读取求片榜单失败", err)
		return
	}
	transport.OK(w, map[string]any{"list": list})
}

// SetWishlistStatus 更新一条求片需求状态（pending | fulfilled | ignored）。
func (h *AdminHome) SetWishlistStatus(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	if !decodeJSON(w, r, &in) || in.ID <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "请提供有效记录 ID")
		return
	}
	if h.wishlist == nil {
		transport.Fail(w, apierr.Internal)
		return
	}
	if err := h.wishlist.SetWishlistStatus(r.Context(), in.ID, in.Status); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "状态无效或记录不存在")
		return
	}
	transport.OKMsg(w, "已更新", nil)
}

// DeleteWishlist 删除一条求片记录。
func (h *AdminHome) DeleteWishlist(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID int64 `json:"id"`
	}
	if !decodeJSON(w, r, &in) || in.ID <= 0 {
		transport.FailMsg(w, apierr.ParamInvalid, "请提供有效记录 ID")
		return
	}
	if h.wishlist == nil {
		transport.Fail(w, apierr.Internal)
		return
	}
	if err := h.wishlist.DeleteWishlist(r.Context(), in.ID); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "记录不存在")
		return
	}
	transport.OKMsg(w, "已删除", nil)
}

// ClearWishlist 批量清理求片记录：scope=done 仅清理已处理（已收录/已忽略），scope=all 清空全部。
func (h *AdminHome) ClearWishlist(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Scope string `json:"scope"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	scope := strings.TrimSpace(in.Scope)
	if scope == "" {
		scope = "all"
	}
	if scope != "done" && scope != "all" {
		transport.FailMsg(w, apierr.ParamInvalid, "清理范围无效")
		return
	}
	if h.wishlist == nil {
		transport.Fail(w, apierr.Internal)
		return
	}
	deleted, err := h.wishlist.ClearWishlist(r.Context(), scope)
	if err != nil {
		failInternal(w, r, "清理求片榜单失败", err)
		return
	}
	transport.OKMsg(w, "已清理", map[string]int64{"deleted": deleted})
}

// GetWebSearchKey 只回联网搜索密钥配置状态与掩码，绝不回明文/密文。
func (h *AdminHome) GetWebSearchKey(w http.ResponseWriter, r *http.Request) {
	enc, err := h.settingCipher(r.Context(), websearch.KeyAPIKey)
	if err != nil {
		failInternal(w, r, "读取联网搜索密钥状态失败", err)
		return
	}
	out := map[string]any{"configured": enc != "", "masked": ""}
	if enc != "" {
		out["masked"] = "****"
		if h.llm != nil && h.llm.Secret() != nil {
			if plain, derr := h.llm.Secret().Decrypt(enc); derr == nil {
				out["masked"] = llmconfig.Mask(plain)
			} else {
				applog.From(r.Context()).Warn("联网搜索密钥解密失败", "err", derr.Error())
			}
		}
	}
	transport.OK(w, out)
}

// SaveWebSearchKey 写联网搜索密钥：api_key 空/省略=不改，clear=true 清除；落库前 AES-GCM 加密。
func (h *AdminHome) SaveWebSearchKey(w http.ResponseWriter, r *http.Request) {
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
		updates[websearch.KeyAPIKey] = ""
	case strings.TrimSpace(in.APIKey) != "":
		if h.llm == nil || h.llm.Secret() == nil {
			transport.FailMsg(w, apierr.ParamInvalid, "未配置 ASSISTANT_SECRET_KEY，无法保存联网搜索密钥")
			return
		}
		enc, err := h.llm.Secret().Encrypt(in.APIKey)
		if err != nil {
			failInternal(w, r, "联网搜索密钥加密失败", err)
			return
		}
		updates[websearch.KeyAPIKey] = enc
	default:
		transport.OKMsg(w, "未修改", map[string]int{"updated": 0})
		return
	}
	if err := h.svc.SaveSettings(r.Context(), updates); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, err.Error())
		return
	}
	if h.webSearch != nil {
		h.webSearch.Invalidate()
	}
	h.auditSettingKeys(r, updates)
	transport.OKMsg(w, "已保存", map[string]int{"updated": 1})
}
