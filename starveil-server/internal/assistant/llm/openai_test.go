package llm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testClient(base string) *OpenAI {
	c := NewOpenAI(Env{BaseURL: base, APIKey: "sk-test-secret", Model: "m"})
	c.BaseDelay = time.Millisecond
	c.MaxAttempts = 3
	return c
}

func okBody(content string) string {
	return `{"choices":[{"message":{"content":` + strconvQuote(content) + `},"finish_reason":"stop"}],` +
		`"usage":{"prompt_tokens":12,"completion_tokens":34}}`
}

func strconvQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"', '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case '\n':
			b.WriteString(`\n`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func TestChatParsesResultAndUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer sk-test-secret" {
			t.Errorf("auth header = %q", got)
		}
		_, _ = w.Write([]byte(okBody(`{"intent":"search"}`)))
	}))
	defer srv.Close()

	res, err := testClient(srv.URL).Chat(context.Background(), ChatRequest{Messages: []Message{{Role: "user", Content: "找剧"}}})
	if err != nil {
		t.Fatalf("Chat: %v", err)
	}
	if res.Text != `{"intent":"search"}` {
		t.Fatalf("text = %q", res.Text)
	}
	if res.Usage.InputTokens != 12 || res.Usage.OutputTokens != 34 {
		t.Fatalf("usage = %+v", res.Usage)
	}
	if res.FinishReason != FinishStop {
		t.Fatalf("finish = %q", res.FinishReason)
	}
}

func TestChatRetriesRateLimitThenSucceeds(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"error":"slow down"}`))
			return
		}
		_, _ = w.Write([]byte(okBody("ok")))
	}))
	defer srv.Close()

	if _, err := testClient(srv.URL).Chat(context.Background(), ChatRequest{}); err != nil {
		t.Fatalf("期望重试后成功，实际 %v", err)
	}
	if calls.Load() != 2 {
		t.Fatalf("调用次数 = %d，期望 2", calls.Load())
	}
}

func TestChatDoesNotRetryPayment(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusPaymentRequired)
	}))
	defer srv.Close()

	_, err := testClient(srv.URL).Chat(context.Background(), ChatRequest{})
	var le *Error
	if !errors.As(err, &le) || le.Code != CodePayment {
		t.Fatalf("期望 payment 错误，实际 %v", err)
	}
	if calls.Load() != 1 {
		t.Fatalf("402 不应重试，实际调用 %d 次", calls.Load())
	}
}

func TestChatLengthIsFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"半截"},"finish_reason":"length"}],"usage":{}}`))
	}))
	defer srv.Close()

	_, err := testClient(srv.URL).Chat(context.Background(), ChatRequest{})
	var le *Error
	if !errors.As(err, &le) || le.Code != CodeLength || le.Retriable {
		t.Fatalf("期望不可重试的 length，实际 %v", err)
	}
}

func TestErrorDoesNotLeakKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`upstream saw sk-test-secret`))
	}))
	defer srv.Close()

	_, err := testClient(srv.URL).Chat(context.Background(), ChatRequest{})
	if err == nil {
		t.Fatal("期望错误")
	}
	if strings.Contains(err.Error(), "sk-test-secret") {
		t.Fatalf("错误信息泄露了 key: %v", err)
	}
}
