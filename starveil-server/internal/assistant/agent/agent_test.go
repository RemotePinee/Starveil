package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

// fakeStreamer 按调用顺序返回预设结果，并记录每次请求的消息数。
type fakeStreamer struct {
	results []llm.Result
	calls   []llm.ChatRequest
}

func (f *fakeStreamer) ChatStream(_ context.Context, req llm.ChatRequest, onDelta func(string)) (llm.Result, error) {
	f.calls = append(f.calls, req)
	res := f.results[len(f.calls)-1]
	if onDelta != nil && res.Text != "" {
		onDelta(res.Text)
	}
	return res, nil
}

type echoTool struct {
	called int
	args   []string
}

func (e *echoTool) Name() string { return "search_handbook" }

func (e *echoTool) Schema() map[string]any {
	return map[string]any{"type": "function", "function": map[string]any{"name": "search_handbook"}}
}

func (e *echoTool) Invoke(_ context.Context, args string) (string, error) {
	e.called++
	e.args = append(e.args, args)
	return "手册片段：采集页", nil
}

func TestRunnerNoTools(t *testing.T) {
	f := &fakeStreamer{results: []llm.Result{
		{Text: "直接回答", Usage: llm.Usage{InputTokens: 5, OutputTokens: 7}},
	}}
	r := &Runner{Model: f}
	out, err := r.Run(context.Background(), Agent{Instructions: "sys"}, "问题", func(string) {})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out.Text != "直接回答" || out.Turns != 1 || out.ToolCalls != 0 {
		t.Fatalf("out = %+v", out)
	}
	if out.InputTokens != 5 || out.OutputTokens != 7 {
		t.Fatalf("usage = %+v", out)
	}
}

func TestRunnerToolLoop(t *testing.T) {
	tool := &echoTool{}
	f := &fakeStreamer{results: []llm.Result{
		{
			FinishReason: llm.FinishToolCalls,
			ToolCalls:    []llm.ToolCall{{ID: "c1", Name: "search_handbook", Arguments: `{"query":"采集"}`}},
			Usage:        llm.Usage{InputTokens: 10, OutputTokens: 3},
		},
		{Text: "根据手册：……", Usage: llm.Usage{InputTokens: 20, OutputTokens: 12}},
	}}
	r := &Runner{Model: f}
	out, err := r.Run(context.Background(), Agent{Instructions: "sys", Tools: []Tool{tool}}, "怎么采集", func(string) {})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if tool.called != 1 || tool.args[0] != `{"query":"采集"}` {
		t.Fatalf("tool = %+v", tool)
	}
	if out.Turns != 2 || out.ToolCalls != 1 || out.Text != "根据手册：……" {
		t.Fatalf("out = %+v", out)
	}
	if out.InputTokens != 30 || out.OutputTokens != 15 {
		t.Fatalf("usage 未累计: %+v", out)
	}
	// 第二次请求必须带上 role=tool 的回灌消息，否则模型看不到工具结果。
	second := f.calls[1]
	var hasTool bool
	for _, m := range second.Messages {
		if m.Role == "tool" && m.ToolCallID == "c1" && strings.Contains(m.Content, "手册片段") {
			hasTool = true
		}
	}
	if !hasTool {
		t.Fatalf("工具结果没有回灌: %+v", second.Messages)
	}
}

func TestRunnerUnknownTool(t *testing.T) {
	f := &fakeStreamer{results: []llm.Result{
		{FinishReason: llm.FinishToolCalls, ToolCalls: []llm.ToolCall{{ID: "c1", Name: "rm_rf"}}},
		{Text: "抱歉，没有这个能力"},
	}}
	r := &Runner{Model: f}
	out, err := r.Run(context.Background(), Agent{Instructions: "sys"}, "删库", func(string) {})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out.ToolCalls != 1 {
		t.Fatalf("未知工具也应计一次调用: %+v", out)
	}
	second := f.calls[1]
	for _, m := range second.Messages {
		if m.Role == "tool" && !strings.Contains(m.Content, "没有名为") {
			t.Fatalf("未知工具必须回灌可读错误: %q", m.Content)
		}
	}
}

func TestRunnerMaxTurns(t *testing.T) {
	call := llm.ToolCall{ID: "c", Name: "search_handbook"}
	f := &fakeStreamer{results: []llm.Result{
		{FinishReason: llm.FinishToolCalls, ToolCalls: []llm.ToolCall{call}},
		{FinishReason: llm.FinishToolCalls, ToolCalls: []llm.ToolCall{call}},
		{FinishReason: llm.FinishToolCalls, ToolCalls: []llm.ToolCall{call}},
	}}
	tool := &echoTool{}
	r := &Runner{Model: f, MaxTurns: 2}
	out, err := r.Run(context.Background(), Agent{Instructions: "sys", Tools: []Tool{tool}}, "问", func(string) {})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if out.Turns != 2 || len(f.calls) != 2 {
		t.Fatalf("超出轮数上限仍在请求: turns=%d calls=%d", out.Turns, len(f.calls))
	}
}

type failingTool struct{ err error }

func (f failingTool) Name() string           { return "boom" }
func (f failingTool) Schema() map[string]any { return map[string]any{"type": "function"} }
func (f failingTool) Invoke(context.Context, string) (string, error) {
	return "", f.err
}

// 错误分两类：ToolError 是模型能改的（回灌续跑），其他是系统问题（整轮中断）。
// 混成一种，要么模型永远看不到自己能修的错误，要么一次数据库抖动被当成用户问题。
func TestRunnerToolErrorClassification(t *testing.T) {
	t.Run("ToolError 回灌后续跑", func(t *testing.T) {
		f := &fakeStreamer{results: []llm.Result{
			{FinishReason: llm.FinishToolCalls, ToolCalls: []llm.ToolCall{{ID: "c1", Name: "boom"}}},
			{Text: "改好参数了"},
		}}
		r := &Runner{Model: f}
		out, err := r.Run(context.Background(), Agent{
			Tools: []Tool{failingTool{&ToolError{Msg: "参数 query 不能为空"}}},
		}, "问", nil)
		if err != nil {
			t.Fatalf("ToolError 不该中断: %v", err)
		}
		if out.Turns != 2 || out.Text != "改好参数了" {
			t.Fatalf("out = %+v", out)
		}
		seen := false
		for _, m := range f.calls[1].Messages {
			if m.Role == "tool" && strings.Contains(m.Content, "query 不能为空") {
				seen = true
			}
		}
		if !seen {
			t.Fatalf("ToolError 文本没有回灌: %+v", f.calls[1].Messages)
		}
	})

	t.Run("普通错误上抛", func(t *testing.T) {
		f := &fakeStreamer{results: []llm.Result{
			{FinishReason: llm.FinishToolCalls, ToolCalls: []llm.ToolCall{{ID: "c1", Name: "boom"}}},
		}}
		r := &Runner{Model: f}
		_, err := r.Run(context.Background(), Agent{
			Tools: []Tool{failingTool{errors.New("db down")}},
		}, "问", nil)
		if err == nil {
			t.Fatal("系统错误必须上抛，不能当成模型可改的问题")
		}
	})
}
