package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 工具调用要按 OpenAI 的线上格式收发：请求里是 {id,type,function:{name,arguments}}，
// 响应解析也认同一形状。任一方向不对称，模型就看不到工具或我们读不到调用。
func TestToolCallJSONRoundTrip(t *testing.T) {
	const wire = `{"role":"assistant","content":"","tool_calls":[{"id":"call_1","type":"function","function":{"name":"search_handbook","arguments":"{\"query\":\"采集\"}"}}]}`
	var msg Message
	if err := json.Unmarshal([]byte(wire), &msg); err != nil {
		t.Fatalf("解析消息: %v", err)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Name != "search_handbook" {
		t.Fatalf("tool_calls = %+v", msg.ToolCalls)
	}
	out, err := json.Marshal(msg)
	if err != nil {
		t.Fatalf("序列化: %v", err)
	}
	if !strings.Contains(string(out), `"type":"function"`) || !strings.Contains(string(out), `"name":"search_handbook"`) {
		t.Fatalf("序列化丢了 function 包装: %s", out)
	}
}

// 流式工具调用是分片到达的：同一 index 的 arguments 要拼接，id 只来一次。
func TestChatStreamToolCalls(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		frames := []string{
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_1","function":{"name":"search_handbook","arguments":"{\"query\":"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"\"采集\"}"}}]}}]}`,
			`{"choices":[{"delta":{},"finish_reason":"tool_calls"}]}`,
			`[DONE]`,
		}
		for _, f := range frames {
			_, _ = fmt.Fprintf(w, "data: %s\n\n", f)
		}
	}))
	defer srv.Close()

	c := NewOpenAI(Env{BaseURL: srv.URL, Model: "m", APIKey: "k"})
	res, err := c.ChatStream(context.Background(), ChatRequest{}, nil)
	if err != nil {
		t.Fatalf("ChatStream: %v", err)
	}
	if len(res.ToolCalls) != 1 {
		t.Fatalf("tool_calls = %+v", res.ToolCalls)
	}
	got := res.ToolCalls[0]
	if got.ID != "call_1" || got.Name != "search_handbook" || got.Arguments != `{"query":"采集"}` {
		t.Fatalf("拼装结果 = %+v", got)
	}
	if res.FinishReason != FinishToolCalls {
		t.Fatalf("finish = %q", res.FinishReason)
	}
}
