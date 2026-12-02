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
	"sync"
	"time"
	"unicode/utf8"

	"github.com/RemotePinee/starveil-server/internal/assistant/app"
	"github.com/RemotePinee/starveil-server/internal/domain/apierr"
	"github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/transport"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// WishlistRecorder 登记未收录影片的求片需求。
type WishlistRecorder interface {
	RecordWishlist(ctx context.Context, name, year, typeName string) (int, error)
}

// Assistant 是 C 端聊天与求片入口。
type Assistant struct {
	svc      *app.Service
	accounts *Account
	wishlist WishlistRecorder
}

// NewAssistant 构造处理器；accounts 用来解析登录态与会员档位。
func NewAssistant(svc *app.Service, accounts *Account) *Assistant {
	return &Assistant{svc: svc, accounts: accounts}
}

// SetWishlist 注入未收录求片仓库。
func (h *Assistant) SetWishlist(w WishlistRecorder) *Assistant {
	h.wishlist = w
	return h
}

// Register 挂载聊天与求片接口。
func (h *Assistant) Register(d *transport.Dispatcher) {
	d.Handle(http.MethodPost, "v1.assistant", "chat", h.chat)
	d.Handle(http.MethodPost, "v1.assistant", "wishlist", h.recordWishlist)
}

const assistantCookie = "sf_assistant"

var sessionIDPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

type chatInputBody struct {
	Message  string `json:"message"`
	Platform string `json:"platform"`
}

func (h *Assistant) chat(w http.ResponseWriter, r *http.Request) {
	in, ok := decodeChatBody(w, r)
	if !ok {
		return
	}
	accountID, sessionID, member := h.resolveChatIdentity(w, r)
	flusher, ok := prepareChatSSE(w)
	if !ok {
		return
	}
	release, ok := h.svc.Acquire(clientIP(r))
	if !ok {
		writeSSE(w, flusher, app.Event{Type: "meta", Degraded: true, DegradedReason: app.DegradeTooManyFlow})
		writeSSE(w, flusher, app.Event{Type: "done"})
		return
	}
	defer release()

	h.streamChat(w, r, flusher, app.ChatInput{
		AccountID: accountID, Member: member, IP: clientIP(r), Platform: in.Platform,
		Message: in.Message, SessionID: sessionID, RequestID: transport.RequestIDFrom(r.Context()),
	})
}

func decodeChatBody(w http.ResponseWriter, r *http.Request) (chatInputBody, bool) {
	var in chatInputBody
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		transport.FailMsg(w, apierr.ParamInvalid, "Content-Type 必须是 application/json")
		return in, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2048)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "请求体不是合法 JSON")
		return in, false
	}
	return in, true
}

func (h *Assistant) resolveChatIdentity(w http.ResponseWriter, r *http.Request) (int64, string, bool) {
	accountID, _ := h.accounts.currentAccountOrZero(r)
	sessionID, issued := h.sessionID(w, r)
	if accountID > 0 && !issued && !h.svc.SessionValid(r.Context(), accountID, sessionID) {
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
	return accountID, sessionID, member
}

func prepareChatSSE(w http.ResponseWriter) (http.Flusher, bool) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		transport.Fail(w, apierr.Internal)
		return nil, false
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()
	return flusher, true
}

func (h *Assistant) streamChat(w http.ResponseWriter, r *http.Request, flusher http.Flusher, in app.ChatInput) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(55 * time.Second))
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	var writeMu sync.Mutex
	stopPing := startSSEKeepalive(ctx, &writeMu, w, flusher, 4*time.Second)
	err := h.svc.Chat(ctx, in, func(ev app.Event) {
		writeMu.Lock()
		writeSSE(w, flusher, ev)
		writeMu.Unlock()
	})
	stopPing()
	if err == nil {
		return
	}
	code, msg := "internal", "服务暂时不可用"
	if errors.Is(err, app.ErrInvalidInput) {
		code, msg = "invalid_request", "请输入 1-300 字的找片需求"
	}
	writeMu.Lock()
	writeSSE(w, flusher, app.Event{Type: "error", Code: code, Message: msg})
	writeMu.Unlock()
}

func (h *Assistant) recordWishlist(w http.ResponseWriter, r *http.Request) {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		transport.FailMsg(w, apierr.ParamInvalid, "Content-Type 必须是 application/json")
		return
	}
	if !h.svc.AllowWishlist(r.Context(), clientIP(r)) {
		transport.FailMsg(w, apierr.ParamInvalid, "今天求片次数过多，请明天再试")
		return
	}
	var in struct {
		VodName  string `json:"vod_name"`
		VodYear  string `json:"vod_year"`
		TypeName string `json:"type_name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&in); err != nil {
		transport.FailMsg(w, apierr.ParamInvalid, "请求体不是合法 JSON")
		return
	}
	name := strings.TrimSpace(in.VodName)
	if name == "" || utf8.RuneCountInString(name) > 80 {
		transport.FailMsg(w, apierr.ParamInvalid, "请提供有效的影片名称")
		return
	}
	year := clipRunes(in.VodYear, 16)
	typeName := clipRunes(in.TypeName, 32)
	if h.wishlist == nil {
		transport.OK(w, map[string]any{"recorded": true, "hits": 1})
		return
	}
	hits, err := h.wishlist.RecordWishlist(r.Context(), name, year, typeName)
	if err != nil {
		transport.Fail(w, apierr.Internal)
		return
	}
	transport.OK(w, map[string]any{"recorded": true, "hits": hits})
}

func clipRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max])
}

func startSSEKeepalive(ctx context.Context, mu *sync.Mutex, w http.ResponseWriter, f http.Flusher, interval time.Duration) func() {
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				mu.Lock()
				_, _ = w.Write([]byte(": ping\n\n"))
				f.Flush()
				mu.Unlock()
			}
		}
	}()
	return func() {
		close(done)
		wg.Wait()
	}
}

func (h *Assistant) sessionID(w http.ResponseWriter, r *http.Request) (string, bool) {
	if c, err := r.Cookie(assistantCookie); err == nil && sessionIDPattern.MatchString(c.Value) {
		return c.Value, false
	}
	return h.issueSessionID(w), true
}

func (h *Assistant) issueSessionID(w http.ResponseWriter) string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	id := hex.EncodeToString(b[:])
	http.SetCookie(w, &http.Cookie{
		Name: assistantCookie, Value: id, Path: "/",
		MaxAge: int(30 * time.Minute / time.Second), HttpOnly: true, Secure: true,
		SameSite: http.SameSiteLaxMode,
	})
	return id
}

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

// cardsForWire 把内部卡片转成 DTO；没有可播线路或 Web 不可播短剧时 play_target 输出 null。
func cardsForWire(in []app.Card) []dto.AssistantCard {
	out := make([]dto.AssistantCard, 0, len(in))
	for _, c := range in {
		card := dto.AssistantCard{
			VodID: c.VodID, VodName: c.VodName, VodPic: c.VodPic, VodPicSlide: c.VodPicSlide,
			VodYear: c.VodYear, VodArea: c.VodArea, TypeName: c.TypeName,
			VodBlurb: c.VodBlurb, VodScore: c.VodScore, VodRemarks: c.VodRemarks,
			URLCount: c.URLCount, IsShortPlay: c.IsShortPlay, Availability: c.Availability,
			Reason: c.Reason,
		}
		if c.HasPlay {
			card.PlayTarget = &dto.AssistantPlayTarget{SID: c.PlaySID, Episode: c.PlayEpisode}
		}
		out = append(out, card)
	}
	return out
}
