// Package agent 是「模型 ↔ 工具」的执行层。
//
// 分工（对齐 openai-agents / langgraph 的做法）：
//   - Agent 只声明：instructions 与 tools，不含任何执行逻辑；
//   - Tool 只执行：名字、schema、调用，错误自己兜成可读文本；
//   - Runner 只跑循环：拼消息、分发工具、限制轮数、累计 usage。
//
// 计费、审计、选模型属于业务，留在 app 层，不在这里。
package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

// DefaultMaxTurns 是模型可以连续调工具的上限。
// 超过仍要工具就按最后一轮的文字收尾，避免模型与工具互相踢皮球把一次问答拖死。
const DefaultMaxTurns = 3

// Tool 是一个可调用能力。
type Tool interface {
	Name() string
	// Schema 返回 OpenAI function calling 的单项 schema（type=function）。
	Schema() map[string]any
	// Invoke 接收模型给的参数 JSON，返回给模型看的文本。
	//
	// 返回 *ToolError 表示「模型能自己修的错」（参数不对、查不到），Runner 会把它
	// 作为 tool 消息回灌，让模型改参数重试；其他 error（ctx 取消、内部故障）向上抛，
	// 由调用方决定是重试还是报错——与 langgraph ToolNode 的 handle_tool_errors 同一条边界。
	Invoke(ctx context.Context, args string) (string, error)
}

// ToolError 是模型可自行纠正的工具错误。
type ToolError struct {
	Msg string
}

func (e *ToolError) Error() string { return e.Msg }

// TimeoutTool 是实现方声明自己耗时上限的可选接口；不实现则用 Runner.DefaultToolTimeout。
type TimeoutTool interface {
	Timeout() time.Duration
}

// Agent 是声明式配置：只描述「怎么回答」和「能用什么」，不执行。
type Agent struct {
	Instructions string
	Tools        []Tool
}

// Runner 执行一轮完整的问答（可能包含多次工具调用）。
type Runner struct {
	Model    llm.Streamer
	MaxTurns int
	// ToolTimeout 是单次工具执行的上限，0 表示用 DefaultToolTimeout；
	// 工具实现 TimeoutTool 时以它自己声明的为准。
	ToolTimeout time.Duration
	// Temperature 与 MaxTokens 零值时取默认值 0.3 / 800。
	Temperature float64
	MaxTokens   int
	// OnToolCall 在每次工具执行前触发（可用于向客户端推送进度状态）。
	OnToolCall func(name, args string)
}

// DefaultToolTimeout 兜住「工具卡死不返回」：没有它，一次坏技能会占满整轮预算。
const DefaultToolTimeout = 10 * time.Second

// Result 是一次运行的产出与计量。
type Result struct {
	Text         string
	InputTokens  int
	OutputTokens int
	Turns        int // 实际请求模型的次数
	ToolCalls    int // 实际执行的工具调用次数
}

// Run 跑单轮 turn loop（无前置历史）。
func (r *Runner) Run(ctx context.Context, a Agent, userInput string, onDelta func(string)) (Result, error) {
	return r.RunWithHistory(ctx, a, nil, userInput, onDelta)
}

// RunWithHistory 带历史上下文跑 turn loop：
//
//	请求模型 → 无 tool_calls 则结束；有则执行、把结果作为 role=tool 回灌，再请求。
//
// onDelta 透传给每次模型调用的增量；工具轮次通常没有正文，不会产生重复输出。
func (r *Runner) RunWithHistory(
	ctx context.Context, a Agent, history []llm.Message, userInput string, onDelta func(string),
) (Result, error) {
	msgs := make([]llm.Message, 0, len(history)+2)
	msgs = append(msgs, llm.Message{Role: "system", Content: a.Instructions})
	msgs = append(msgs, history...)
	msgs = append(msgs, llm.Message{Role: "user", Content: userInput})

	tools := make([]map[string]any, 0, len(a.Tools))
	byName := make(map[string]Tool, len(a.Tools))
	for _, t := range a.Tools {
		tools = append(tools, t.Schema())
		byName[t.Name()] = t
	}
	maxTurns := r.MaxTurns
	if maxTurns <= 0 {
		maxTurns = DefaultMaxTurns
	}
	temp := r.Temperature
	if temp <= 0 {
		temp = 0.3
	}
	maxTokens := r.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 800
	}

	var out Result
	for range maxTurns {
		res, err := r.Model.ChatStream(ctx, llm.ChatRequest{
			Messages:    msgs,
			Tools:       tools,
			Temperature: temp,
			MaxTokens:   maxTokens,
		}, onDelta)
		if err != nil {
			return out, err
		}
		out.Turns++
		out.InputTokens += res.Usage.InputTokens
		out.OutputTokens += res.Usage.OutputTokens
		out.Text = res.Text
		if len(res.ToolCalls) == 0 {
			return out, nil
		}
		msgs = append(msgs, llm.Message{Role: "assistant", Content: res.Text, ToolCalls: res.ToolCalls})
		for _, tc := range res.ToolCalls {
			out.ToolCalls++
			if r.OnToolCall != nil {
				r.OnToolCall(tc.Name, tc.Arguments)
			}
			body, ierr := invoke(ctx, byName, tc, r.toolTimeout())
			if ierr != nil {
				// 非 ToolError：ctx 取消或内部故障，整轮无法继续，交给调用方处理。
				return out, ierr
			}
			msgs = append(msgs, llm.Message{Role: "tool", ToolCallID: tc.ID, Content: body})
		}
	}
	// 轮数用尽：把最后一轮的文字交给调用方，没有正文时由调用方兜底。
	return out, nil
}

// toolTimeout 解析单次工具执行的超时：Runner 显式设置优先，否则用默认值。
func (r *Runner) toolTimeout() time.Duration {
	if r.ToolTimeout > 0 {
		return r.ToolTimeout
	}
	return DefaultToolTimeout
}

// invoke 分发一次工具调用。
//
// 三类失败的处理边界（与 langgraph ToolNode 一致）：
//   - 未知工具 / panic / 参数不对 → 文本回灌，模型可以改；
//   - ctx 已取消 → 返回 ctx 错误，整轮中断（继续调模型没有意义）；
//   - 其他 error → 原样上抛，由调用方决定重试或报错。
func invoke(ctx context.Context, byName map[string]Tool, tc llm.ToolCall, fallback time.Duration) (out string, err error) {
	tool, ok := byName[tc.Name]
	if !ok {
		return "没有名为 " + tc.Name + " 的工具", nil
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	timeout := fallback
	if tt, ok := tool.(TimeoutTool); ok && tt.Timeout() > 0 {
		timeout = tt.Timeout()
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	defer func() {
		if p := recover(); p != nil {
			out, err = fmt.Sprintf("工具 %s 执行时崩溃：%v", tc.Name, p), nil
		}
	}()
	text, ierr := tool.Invoke(cctx, tc.Arguments)
	if ierr != nil {
		var te *ToolError
		if errors.As(ierr, &te) {
			return te.Msg, nil
		}
		return "", ierr
	}
	return text, nil
}

// DecodeArgs 把模型给的参数 JSON 解成 map；坏 JSON 返回空 map（工具自己给默认值）。
//
// 单独导出是因为不同厂商会在空参数时给 ""、"{ }" 或省略字段，解析规则只该有一份。
func DecodeArgs(raw string) map[string]any {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}
	}
	out := map[string]any{}
	_ = json.Unmarshal([]byte(raw), &out)
	return out
}
