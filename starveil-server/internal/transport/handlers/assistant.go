package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/app"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// Assistant 是 C 端聊天入口（SSE）。
type Assistant struct {
	svc      *app.Service
	accounts *Account
}

// NewAssistant 构造处理器；accounts 用来解析登录态与会员档位。
func NewAssistant(svc *app.Service, accounts *Account) *Assistant {
	return &Assistant{svc: svc, accounts: accounts}
}

// Register 挂载聊天接口。
func (h *Assistant) Register(d *transport.Dispatcher) {
	d.Handle(http.MethodPost, "v1.assistant", "chat", h.chat)
}

const assistantCookie = "sf_assistant"

var sessionIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

func (h *Assistant) chat(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Message string `json:"message"`
	}
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		transport.FailMsg(w, apierr.ParamInvalid, "Content-Type 必须是 application/json")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "请求体不是合法 JSON")
		return
	}
	accountID, _ := h.accounts.currentAccountOrZero(r)
	sessionID, issued := h.sessionID(w, r)
	// 本次刚签发的 id 还没写 owner，跳过校验；只有请求带来的旧 cookie 校验不过才轮换。
	if accountID > 0 && !issued && !h.svc.SessionValid(r.Context(), accountID, sessionID) {
		// 换号/登出后复用同一 cookie：重发一个干净会话，避免把上一个人的历史喂给模型。
		sessionID = h.issueSessionID(w)
	}
	member := false
	if accountID > 0 {
		ok, err := h.accounts.svc.IsMember(r.Context(), accountID)
		if err != nil {
			log.From(r.Context()).Warn("助手会员判定失败，按普通用户处理", "err", err.Error())
		}
		member = ok
	}
	flusher, ok := w.(http.Flusher)
	if !ok {
		transport.Fail(w, apierr.Internal)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	release, ok := h.svc.Acquire(clientIP(r))
	if !ok {
		// 按契约走降级而不是 error：客户端只认 meta.degraded_reason。
		writeSSE(w, flusher, app.Event{Type: "meta", Degraded: true, DegradedReason: app.DegradeTooManyFlow})
		writeSSE(w, flusher, app.Event{Type: "done"})
		return
	}
	defer release()

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	err := h.svc.Chat(ctx, app.ChatInput{
		AccountID: accountID, Member: member, IP: clientIP(r),
		Message: in.Message, SessionID: sessionID, RequestID: transport.RequestIDFrom(r.Context()),
	}, func(ev app.Event) {
		writeSSE(w, flusher, ev)
	})
	if err != nil {
		code := "internal"
		msg := "服务暂时不可用"
		if errors.Is(err, app.ErrInvalidInput) {
			code, msg = "invalid_request", "请输入 1-300 字的找片需求"
		}
		writeSSE(w, flusher, app.Event{Type: "error", Code: code, Message: msg})
	}
}

// sessionID 读 HttpOnly 会话 cookie；非法/缺失时签发新值。
// issued 表示本次刚签发：调用方不要再做 owner 校验并二次轮换。
func (h *Assistant) sessionID(w http.ResponseWriter, r *http.Request) (string, bool) {
	if c, err := r.Cookie(assistantCookie); err == nil && sessionIDPattern.MatchString(c.Value) {
		return c.Value, false
	}
	return h.issueSessionID(w), true
}

// issueSessionID 生成并下发新的助手会话 cookie。
func (h *Assistant) issueSessionID(w http.ResponseWriter) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	id := hex.EncodeToString(b[:])
	// 会话 cookie 只走 HTTPS：线上由反代终止 TLS；本地 http 开发时浏览器会丢弃它，
	// 表现为多轮记忆失效，不影响单轮问答。
	http.SetCookie(w, &http.Cookie{
		Name: assistantCookie, Value: id, Path: "/",
		MaxAge: int(30 * time.Minute / time.Second), HttpOnly: true, Secure: true,
		SameSite: http.SameSiteLaxMode,
	})
	return id
}

// expireAssistantCookie 清掉助手会话 cookie；属性必须与签发时一致。
func expireAssistantCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // 与签发一致：Secure/HttpOnly/SameSite 均显式开启
		Name: assistantCookie, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: true, SameSite: http.SameSiteLaxMode,
	})
}

func writeSSE(w http.ResponseWriter, f http.Flusher, ev app.Event) {
	var err error
	var b []byte
	if ev.Type == "cards" {
		b, err = json.Marshal(struct {
			Type  string              `json:"type"`
			Cards []dto.AssistantCard `json:"cards"`
		}{Type: "cards", Cards: cardsForWire(ev.Cards)})
	} else {
		b, err = json.Marshal(ev)
	}
	if err != nil {
		return
	}
	_, _ = w.Write([]byte("data: "))
	_, _ = w.Write(b)
	_, _ = w.Write([]byte("\n\n"))
	f.Flush()
}

// cardsForWire 把内部卡片转成 DTO；没有可播线路时 play_target 输出 null。
func cardsForWire(in []app.Card) []dto.AssistantCard {
	out := make([]dto.AssistantCard, 0, len(in))
	for _, c := range in {
		card := dto.AssistantCard{
			VodID: c.VodID, VodName: c.VodName, VodPic: c.VodPic, VodPicSlide: c.VodPicSlide,
			VodYear: c.VodYear, VodArea: c.VodArea, TypeName: c.TypeName,
			VodBlurb: c.VodBlurb, VodScore: c.VodScore, URLCount: c.URLCount, Reason: c.Reason,
		}
		if c.HasPlay {
			card.PlayTarget = &dto.AssistantPlayTarget{SID: c.PlaySID, Episode: c.PlayEpisode}
		}
		out = append(out, card)
	}
	return out
}
