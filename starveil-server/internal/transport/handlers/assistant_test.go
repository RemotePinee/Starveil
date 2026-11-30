package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/assistant/app"
)

func TestCardsForWirePlayTargetAndNull(t *testing.T) {
	out := cardsForWire([]app.Card{
		{VodID: 1, VodName: "有线路", HasPlay: true, PlaySID: 2, PlayEpisode: 5},
		{VodID: 2, VodName: "无线路"},
	})
	if len(out) != 2 {
		t.Fatalf("len = %d", len(out))
	}
	if out[0].PlayTarget == nil || out[0].PlayTarget.SID != 2 || out[0].PlayTarget.Episode != 5 {
		t.Fatalf("play target = %+v", out[0].PlayTarget)
	}
	if out[1].PlayTarget != nil {
		t.Fatalf("no play target expected, got %+v", out[1].PlayTarget)
	}
	b, _ := json.Marshal(out[1])
	if string(b) == "" {
		t.Fatal("marshal failed")
	}
	var got map[string]any
	_ = json.Unmarshal(b, &got)
	if v, ok := got["play_target"]; !ok || v != nil {
		t.Fatalf("play_target must be null, got %#v", got["play_target"])
	}
}

func TestChatSSEWritesEventsThroughFlusher(t *testing.T) {
	svc := app.New(app.Model{}, nil, nil, nil, nil, nil)
	h := NewAssistant(svc, &Account{})
	rec := httptest.NewRecorder()
	recw := &flushingRecorder{ResponseRecorder: rec}
	req := httptest.NewRequest(http.MethodPost, "/api/v1.assistant/chat", strings.NewReader(`{"message":"繁花"}`))
	req.Header.Set("Content-Type", "application/json")
	h.chat(recw, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("content-type = %q", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{"data: ", `"type":"meta"`, `"degraded_reason":"redis_unavailable"`, `"type":"done"`} {
		if !strings.Contains(body, want) {
			t.Fatalf("body missing %q: %s", want, body)
		}
	}
}

func TestChatRejectsNonJSONContentType(t *testing.T) {
	h := NewAssistant(app.New(app.Model{}, nil, nil, nil, nil, nil), &Account{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1.assistant/chat", strings.NewReader("message=hi"))
	h.chat(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"code":400`) {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

// flushingRecorder 模拟中间件包装后仍实现 http.Flusher 的 writer。
type flushingRecorder struct{ *httptest.ResponseRecorder }

func (f *flushingRecorder) Flush() { f.ResponseRecorder.Flush() }

func TestChatStreamLimitReturnsDegradedMeta(t *testing.T) {
	svc := app.New(app.Model{}, nil, nil, nil, nil, nil)
	if _, ok := svc.Acquire("192.0.2.1"); !ok {
		t.Fatal("first stream")
	}
	if _, ok := svc.Acquire("192.0.2.1"); !ok {
		t.Fatal("second stream")
	}
	h := NewAssistant(svc, &Account{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1.assistant/chat", strings.NewReader(`{"message":"繁花"}`))
	req.Header.Set("Content-Type", "application/json")
	h.chat(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, `"degraded_reason":"too_many_streams"`) || !strings.Contains(body, `"type":"done"`) {
		t.Fatalf("body = %s", body)
	}
	if strings.Contains(body, `"type":"error"`) {
		t.Fatalf("too_many_streams 必须走 meta 降级，不是 error: %s", body)
	}
}

func TestExpireAssistantCookieOnLogout(t *testing.T) {
	rec := httptest.NewRecorder()
	clearSessionCookies(rec, httptest.NewRequest(http.MethodPost, "/api/v1.auth/logout", nil))
	var found bool
	for _, c := range rec.Result().Cookies() {
		if c.Name == assistantCookie {
			found = true
			if c.MaxAge >= 0 || c.Value != "" || c.Path != "/" || !c.HttpOnly || !c.Secure {
				t.Fatalf("cookie = %+v", c)
			}
		}
	}
	if !found {
		t.Fatal("登出必须清 sf_assistant")
	}
}

func TestSessionIDIssuedOnce(t *testing.T) {
	h := NewAssistant(app.New(app.Model{}, nil, nil, nil, nil, nil), &Account{})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1.assistant/chat", nil)
	id, issued := h.sessionID(rec, req)
	if !issued || id == "" {
		t.Fatalf("首次应签发新会话: id=%q issued=%v", id, issued)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != assistantCookie || cookies[0].Value != id {
		t.Fatalf("首次只能下发一条 sf_assistant: %+v", cookies)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1.assistant/chat", nil)
	req2.AddCookie(&http.Cookie{Name: assistantCookie, Value: id})
	rec2 := httptest.NewRecorder()
	id2, issued2 := h.sessionID(rec2, req2)
	if issued2 || id2 != id {
		t.Fatalf("已有 cookie 不应重发: id=%q issued=%v", id2, issued2)
	}
	if len(rec2.Result().Cookies()) != 0 {
		t.Fatalf("已有 cookie 不应再 Set-Cookie: %+v", rec2.Result().Cookies())
	}
}
