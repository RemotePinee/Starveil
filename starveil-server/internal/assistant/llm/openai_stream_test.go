package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatStreamForwardsTools(t *testing.T) {
	var sawTools bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var req map[string]any
		if json.Unmarshal(raw, &req) == nil {
			if list, ok := req["tools"].([]any); ok && len(list) == 1 {
				sawTools = true
			}
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\n")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := NewOpenAI(Env{BaseURL: srv.URL, Model: "m", APIKey: "k"})
	_, err := c.ChatStream(context.Background(), ChatRequest{
		Tools: []map[string]any{{"type": "function", "function": map[string]any{"name": "search_vod"}}},
	}, nil)
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if !sawTools {
		t.Fatal("ChatStream must forward tools in request body")
	}
}

func TestChatStream(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		flusher, _ := w.(http.Flusher)
		for _, part := range []string{"你", "好"} {
			_, _ = fmt.Fprintf(w, "data: {\"choices\":[{\"delta\":{\"content\":%q}}]}\n\n", part)
			if flusher != nil {
				flusher.Flush()
			}
		}
		_, _ = fmt.Fprint(w, "data: {\"choices\":[{\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":2}}\n\n")
		_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := NewOpenAI(Env{BaseURL: srv.URL, Model: "m", APIKey: "k"})
	var deltas strings.Builder
	res, err := c.ChatStream(context.Background(), ChatRequest{}, func(s string) {
		deltas.WriteString(s)
	})
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if res.Text != "你好" || deltas.String() != "你好" {
		t.Fatalf("text=%q deltas=%q", res.Text, deltas.String())
	}
	if res.Usage.InputTokens != 3 || res.Usage.OutputTokens != 2 {
		t.Fatalf("usage=%+v", res.Usage)
	}
	if res.FinishReason != FinishStop {
		t.Fatalf("finish=%q", res.FinishReason)
	}
}

func TestChatStreamBadStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"bad key"}`))
	}))
	defer srv.Close()

	c := NewOpenAI(Env{BaseURL: srv.URL, Model: "m", APIKey: "k"})
	_, err := c.ChatStream(context.Background(), ChatRequest{}, nil)
	if err == nil {
		t.Fatal("401 应返回错误")
	}
	var e *Error
	if !errors.As(err, &e) || e.Code == "" {
		t.Fatalf("err = %#v", err)
	}
}
