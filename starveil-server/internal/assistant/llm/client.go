// Package llm 是模型调用的 L2 契约与厂商适配层。
//
// 业务代码只依赖 Client；厂商差异只允许出现在 adapters（本包内 openai.go）。
// 密钥只从环境变量读，不进数据库、不进日志。
package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// FinishReason 是模型结束原因。
type FinishReason string

const (
	FinishStop          FinishReason = "stop"
	FinishToolCalls     FinishReason = "tool_calls"
	FinishLength        FinishReason = "length"
	FinishContentFilter FinishReason = "content_filter"
)

// ToolCall 是模型请求调用的一次工具调用。
//
// Arguments 保留厂商给的原始 JSON 字符串：不同厂商对空参数、类型不匹配的容忍度不同，
// 统一在这里解析反而会丢掉模型原本的意图，调用方按需解。
type ToolCall struct {
	ID        string
	Name      string
	Arguments string
}

// Message 是一条对话消息。
//
// role=tool 时用 ToolCallID 指回触发它的调用；assistant 请求工具时 ToolCalls 非空。
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
}

// ChatRequest 是调用参数；不包含任何用户敏感数据以外的字段。
type ChatRequest struct {
	Model          string
	Messages       []Message
	Temperature    float64
	MaxTokens      int
	ResponseFormat string // "json_object" 时要求厂商按 JSON 输出
	// Tools 是 OpenAI function calling 的 tools 数组，直接透传；nil 表示不让模型调工具。
	Tools []map[string]any
}

// Usage 是 token 计量。
type Usage struct {
	InputTokens  int
	OutputTokens int
}

// Result 是归一化后的响应。
type Result struct {
	Text         string
	Reasoning    string
	FinishReason FinishReason
	ToolCalls    []ToolCall
	Usage        Usage
	Raw          json.RawMessage
	TTFB         int // 首字节耗时（毫秒），仅成本记录
}

// MarshalJSON 按 OpenAI 的线上格式输出工具调用（id + type=function + function 对象）。
func (t ToolCall) MarshalJSON() ([]byte, error) {
	var fn struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	}
	fn.Name, fn.Arguments = t.Name, t.Arguments
	return json.Marshal(struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function any    `json:"function"`
	}{ID: t.ID, Type: "function", Function: fn})
}

// UnmarshalJSON 读回同一格式；厂商偶尔省略 Arguments，按空串处理而不是报错。
func (t *ToolCall) UnmarshalJSON(b []byte) error {
	var raw struct {
		ID       string `json:"id"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	t.ID, t.Name, t.Arguments = raw.ID, raw.Function.Name, raw.Function.Arguments
	return nil
}

// Client 是 L2 接口。
type Client interface {
	Chat(ctx context.Context, req ChatRequest) (Result, error)
}

// 错误码固定枚举，handler 不关心厂商原文。
const (
	CodeNotConfigured = "not_configured"
	CodeAuth          = "auth"
	CodePayment       = "payment"
	CodeRateLimited   = "rate_limited"
	CodeTimeout       = "timeout"
	CodeNetwork       = "network"
	CodeBadRequest    = "bad_request"
	CodeServerError   = "server_error"
	CodeContentFilter = "content_filter"
	CodeLength        = "length"
	CodeInvalidResp   = "invalid_response"
)

// Error 是归一化错误；Message 不得包含 API key。
type Error struct {
	Code      string
	Vendor    string
	Retriable bool
	Message   string
}

func (e *Error) Error() string {
	return fmt.Sprintf("llm: %s/%s retriable=%t: %s", e.Vendor, e.Code, e.Retriable, e.Message)
}

// IsError 便于上层判断。
func IsError(err error) bool {
	var e *Error
	return errors.As(err, &e)
}

// Retriable 报告错误是否值得重试；非 llm.Error 一律不重试。
func Retriable(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Retriable
}

// Env 是外部模型的环境变量配置。
type Env struct {
	BaseURL string
	APIKey  string
	Model   string
}

// FromEnv 读取 ASSISTANT_LLM_*；缺少任一项返回 false（调用方走降级，不报错）。
func FromEnv() (Env, bool) {
	env := Env{
		BaseURL: strings.TrimRight(strings.TrimSpace(os.Getenv("ASSISTANT_LLM_BASE_URL")), "/"),
		APIKey:  strings.TrimSpace(os.Getenv("ASSISTANT_LLM_API_KEY")),
		Model:   strings.TrimSpace(os.Getenv("ASSISTANT_LLM_MODEL")),
	}
	return env, env.BaseURL != "" && env.APIKey != "" && env.Model != ""
}

// Redact 把错误文本里的 key 去掉；日志与错误归一化都走它。
func Redact(s, key string) string {
	if key == "" {
		return s
	}
	return strings.ReplaceAll(s, key, "***")
}
