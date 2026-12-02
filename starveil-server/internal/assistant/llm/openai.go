package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"strings"
	"time"
)

// OpenAI 适配 OpenAI 兼容的 /chat/completions（JSON 模式，非流式）。
//
// 流式协议（SSE/tool_calls）暂不实现：C 端只做意图抽取，一次 JSON 回复就够；
// 后台问答同样一次调用。真正需要流式时在同一个适配器里补 stream，不动 L2。
type OpenAI struct {
	BaseURL string
	APIKey  string
	Model   string
	Vendor  string

	HTTP        *http.Client
	MaxAttempts int           // 含首次；默认 3（= 重试 2 次）
	BaseDelay   time.Duration // 退避基准；测试注小值
	TTFBTimeout time.Duration // 等待响应头；默认 15s（非流式需等模型整段生成完才发头）
}

// NewOpenAI 用环境配置构造适配器。
func NewOpenAI(env Env) *OpenAI {
	return &OpenAI{
		BaseURL: env.BaseURL,
		APIKey:  env.APIKey,
		Model:   env.Model,
		Vendor:  "openai",
		HTTP: &http.Client{Transport: &http.Transport{
			ResponseHeaderTimeout: 15 * time.Second,
			ForceAttemptHTTP2:     true,
		}},
		MaxAttempts: 3,
		BaseDelay:   200 * time.Millisecond,
		TTFBTimeout: 15 * time.Second,
	}
}

// Chat 调一次模型；429/5xx/超时可重试，其余立即失败。
func (c *OpenAI) Chat(ctx context.Context, req ChatRequest) (Result, error) {
	if req.Model == "" {
		req.Model = c.Model
	}
	var last error
	for attempt := range c.MaxAttempts {
		if attempt > 0 {
			if !sleepBackoff(ctx, c.BaseDelay, attempt) {
				return Result{}, ctxErr(ctx, c.Vendor)
			}
		}
		res, err := c.once(ctx, req)
		if err == nil {
			return res, nil
		}
		last = err
		if !Retriable(err) {
			return Result{}, err
		}
	}
	return Result{}, last
}

type oaRequest struct {
	Model          string           `json:"model"`
	Messages       []Message        `json:"messages"`
	Temperature    float64          `json:"temperature,omitempty"`
	MaxTokens      int              `json:"max_tokens,omitempty"`
	ResponseFormat *oaRespFmt       `json:"response_format,omitempty"`
	Tools          []map[string]any `json:"tools,omitempty"`
	Stream         bool             `json:"stream"`
}

type oaRespFmt struct {
	Type string `json:"type"`
}

type oaResponse struct {
	Choices []struct {
		Message struct {
			Content          string     `json:"content"`
			ReasoningContent string     `json:"reasoning_content"`
			ToolCalls        []ToolCall `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

// Streamer 是支持增量输出的适配器；handler 用类型断言探测，不塞进 Client 接口，
// 以免所有 fake 实现被迫补一个用不到的方法。
type Streamer interface {
	ChatStream(ctx context.Context, req ChatRequest, onDelta func(string)) (Result, error)
}

// ChatStream 走 SSE：边收边回调，返回拼好的完整结果。
//
// usage 只有部分厂商在最后一块给；没给时 token 数为 0，调用方按「未知成本」处理，
// 不要拿 0 当免费。ctx 取消时立即返回，已经吐出的片段由调用方决定是否保留。
func (c *OpenAI) ChatStream(ctx context.Context, req ChatRequest, onDelta func(string)) (Result, error) {
	if req.Model == "" {
		req.Model = c.Model
	}
	httpReq, err := c.newStreamRequest(ctx, req)
	if err != nil {
		return Result{}, err
	}
	start := time.Now()
	resp, err := c.HTTP.Do(httpReq)
	ttfb := int(time.Since(start).Milliseconds())
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctxErr(ctx, c.Vendor)
		}
		return Result{}, &Error{Code: CodeNetwork, Vendor: c.Vendor, Retriable: true, Message: trim(Redact(err.Error(), c.APIKey), 200)}
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<16))
		return Result{}, httpError(c.Vendor, resp.StatusCode, raw, c.APIKey)
	}
	res, err := consumeSSEStream(ctx, resp.Body, c.Vendor, onDelta)
	if err != nil {
		return Result{}, err
	}
	res.TTFB = ttfb
	return res, nil
}

func (c *OpenAI) newStreamRequest(ctx context.Context, req ChatRequest) (*http.Request, error) {
	body := oaRequest{
		Model: req.Model, Messages: req.Messages,
		Temperature: req.Temperature, MaxTokens: req.MaxTokens,
		Tools: req.Tools, Stream: true,
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, &Error{Code: CodeInvalidResp, Vendor: c.Vendor, Message: "请求编码失败"}
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return nil, &Error{Code: CodeBadRequest, Vendor: c.Vendor, Message: "请求构造失败"}
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	httpReq.Header.Set("Accept", "text/event-stream")
	return httpReq, nil
}

type sseToolCallDelta struct {
	Index    int    `json:"index"`
	ID       string `json:"id"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type sseStreamChunk struct {
	Choices []struct {
		Delta struct {
			Content   string             `json:"content"`
			ToolCalls []sseToolCallDelta `json:"tool_calls"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
	} `json:"usage"`
}

func consumeSSEStream(ctx context.Context, body io.Reader, vendor string, onDelta func(string)) (Result, error) {
	var full strings.Builder
	var usage Usage
	var finish FinishReason
	calls := map[int]*ToolCall{}
	var callOrder []int

	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk sseStreamChunk
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue // 心跳/注释块，跳过
		}
		applySSEChunk(&chunk, &full, &finish, calls, &callOrder, onDelta)
		if chunk.Usage != nil {
			usage.InputTokens = chunk.Usage.PromptTokens
			usage.OutputTokens = chunk.Usage.CompletionTokens
		}
	}
	if err := scanner.Err(); err != nil && ctx.Err() == nil {
		return Result{}, &Error{Code: CodeNetwork, Vendor: vendor, Retriable: true, Message: "流读取中断"}
	}
	toolCalls := make([]ToolCall, 0, len(callOrder))
	for _, idx := range callOrder {
		toolCalls = append(toolCalls, *calls[idx])
	}
	return Result{Text: full.String(), FinishReason: finish, ToolCalls: toolCalls, Usage: usage}, nil
}

func applySSEChunk(
	chunk *sseStreamChunk, full *strings.Builder, finish *FinishReason,
	calls map[int]*ToolCall, callOrder *[]int, onDelta func(string),
) {
	for _, ch := range chunk.Choices {
		if ch.Delta.Content != "" {
			full.WriteString(ch.Delta.Content)
			if onDelta != nil {
				onDelta(ch.Delta.Content)
			}
		}
		// 工具调用是增量的：同一 index 的 arguments 分片拼接，id/name 一般只来一次。
		for _, tc := range ch.Delta.ToolCalls {
			call, ok := calls[tc.Index]
			if !ok {
				call = &ToolCall{}
				calls[tc.Index] = call
				*callOrder = append(*callOrder, tc.Index)
			}
			if tc.ID != "" {
				call.ID = tc.ID
			}
			call.Name += tc.Function.Name
			call.Arguments += tc.Function.Arguments
		}
		if ch.FinishReason != "" {
			*finish = FinishReason(ch.FinishReason)
		}
	}
}

func (c *OpenAI) once(ctx context.Context, req ChatRequest) (Result, error) {
	body := oaRequest{
		Model:       req.Model,
		Messages:    req.Messages,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
		Tools:       req.Tools,
	}
	if req.ResponseFormat != "" {
		body.ResponseFormat = &oaRespFmt{Type: req.ResponseFormat}
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return Result{}, &Error{Code: CodeInvalidResp, Vendor: c.Vendor, Message: "请求编码失败"}
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return Result{}, &Error{Code: CodeBadRequest, Vendor: c.Vendor, Message: "请求构造失败"}
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)

	start := time.Now()
	resp, err := c.HTTP.Do(httpReq)
	ttfb := int(time.Since(start).Milliseconds())
	if err != nil {
		if ctx.Err() != nil {
			return Result{}, ctxErr(ctx, c.Vendor)
		}
		msg := Redact(err.Error(), c.APIKey)
		if strings.Contains(strings.ToLower(msg), "timeout") || strings.Contains(msg, "deadline") {
			return Result{}, &Error{Code: CodeTimeout, Vendor: c.Vendor, Retriable: true, Message: "等待响应超时"}
		}
		return Result{}, &Error{Code: CodeNetwork, Vendor: c.Vendor, Retriable: true, Message: trim(msg, 200)}
	}
	defer func() { _ = resp.Body.Close() }()

	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode != http.StatusOK {
		return Result{}, httpError(c.Vendor, resp.StatusCode, raw, c.APIKey)
	}

	return parseResponse(c.Vendor, raw, ttfb)
}

// parseResponse 把厂商 JSON 归一化成 Result；finish_reason 非 stop 视为失败。
func parseResponse(vendor string, raw []byte, ttfb int) (Result, error) {
	var out oaResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		return Result{}, &Error{Code: CodeInvalidResp, Vendor: vendor, Message: "响应不是合法 JSON"}
	}
	if len(out.Choices) == 0 {
		return Result{}, &Error{Code: CodeInvalidResp, Vendor: vendor, Message: "响应没有 choices"}
	}
	choice := out.Choices[0]
	reason := FinishReason(choice.FinishReason)
	switch reason {
	case FinishLength:
		return Result{}, &Error{Code: CodeLength, Vendor: vendor, Message: "输出被截断（finish_reason=length）"}
	case FinishContentFilter:
		return Result{}, &Error{Code: CodeContentFilter, Vendor: vendor, Message: "内容被厂商过滤"}
	case "", FinishStop, FinishToolCalls:
		// ok
	default:
		return Result{}, &Error{Code: CodeInvalidResp, Vendor: vendor, Message: "未知 finish_reason: " + string(reason)}
	}

	return Result{
		Text:         choice.Message.Content,
		Reasoning:    choice.Message.ReasoningContent,
		FinishReason: reason,
		ToolCalls:    choice.Message.ToolCalls,
		Usage:        Usage{InputTokens: out.Usage.PromptTokens, OutputTokens: out.Usage.CompletionTokens},
		Raw:          json.RawMessage(trim(string(raw), 4096)),
		TTFB:         ttfb,
	}, nil
}

// httpError 把厂商状态码归一化成固定错误码。
func httpError(vendor string, status int, body []byte, apiKey string) error {
	msg := trim(Redact(string(body), apiKey), 200)
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return &Error{Code: CodeAuth, Vendor: vendor, Message: "认证失败"}
	case status == http.StatusPaymentRequired:
		return &Error{Code: CodePayment, Vendor: vendor, Message: "余额不足"}
	case status == http.StatusTooManyRequests:
		return &Error{Code: CodeRateLimited, Vendor: vendor, Retriable: true, Message: "触发限流"}
	case status >= 500:
		return &Error{Code: CodeServerError, Vendor: vendor, Retriable: true, Message: fmt.Sprintf("上游 %d: %s", status, msg)}
	case status >= 400:
		return &Error{Code: CodeBadRequest, Vendor: vendor, Message: fmt.Sprintf("请求被拒 %d: %s", status, msg)}
	default:
		return &Error{Code: CodeInvalidResp, Vendor: vendor, Message: fmt.Sprintf("异常状态 %d", status)}
	}
}

func ctxErr(ctx context.Context, vendor string) error {
	if ctx.Err() == context.DeadlineExceeded {
		return &Error{Code: CodeTimeout, Vendor: vendor, Retriable: true, Message: "调用超时"}
	}
	return &Error{Code: CodeTimeout, Vendor: vendor, Retriable: true, Message: "调用被取消"}
}

// sleepBackoff 指数退避 + 抖动；429 优先用 Retry-After。
func sleepBackoff(ctx context.Context, base time.Duration, attempt int) bool {
	delay := base << (attempt - 1)
	if delay > 2*time.Second {
		delay = 2 * time.Second
	}
	// 抖动 50%-150%，避免同步重试。
	delay = time.Duration(float64(delay) * (0.5 + rand.Float64())) //nolint:gosec // 仅退避抖动，不是安全随机
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func trim(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n]
}
