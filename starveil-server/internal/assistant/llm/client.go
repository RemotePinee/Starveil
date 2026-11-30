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

// Message 是一条对话消息。
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatRequest 是调用参数；不包含任何用户敏感数据以外的字段。
type ChatRequest struct {
	Model          string
	Messages       []Message
	Temperature    float64
	MaxTokens      int
	ResponseFormat string // "json_object" 时要求厂商按 JSON 输出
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
	Usage        Usage
	Raw          json.RawMessage
	TTFB         int // 首字节耗时（毫秒），仅成本记录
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
