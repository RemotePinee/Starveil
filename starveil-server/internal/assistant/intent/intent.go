// Package intent 把用户的自然语言转成结构化搜索参数。
//
// 模型只做意图解析：输入只有用户文本与会话摘要，不传片卡、线路、权益或库结构；
// 输出必须是本包定义的 JSON，服务端按白名单校验后再查库。
package intent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

// Intent 是模型输出的结构（也是 C 端模板拼答案的依据）。
type Intent struct {
	Intent     string   `json:"intent"` // search | detail | play | similar | help
	Keyword    string   `json:"keyword"`
	Category   string   `json:"category"`
	Area       string   `json:"area"`
	Year       string   `json:"year"`
	Language   string   `json:"language"`
	Quality    string   `json:"quality"` // hd | 4k
	Sort       string   `json:"sort"`    // "" | latest | hits | score
	VodID      int      `json:"vod_id"`
	Episode    int      `json:"episode"`
	Sid        int      `json:"sid"`
	Confidence float64  `json:"confidence"`
	Missing    []string `json:"missing"`
}

// ErrInvalid 表示模型输出不可用；调用方应降级为关键词搜索，不要回错误给用户。
var ErrInvalid = errors.New("assistant: 意图输出不可用")

func allowedIntent(s string) bool {
	switch s {
	case "search", "detail", "play", "similar", "help":
		return true
	default:
		return false
	}
}

// Prompt 是 system 消息：只描述输出 JSON 的形状与边界。
//
// 不包含表名/设置 key/表结构；不要在这里追加任何库信息。
const Prompt = `你是影视站的意图解析器。只输出一个 JSON 对象，不要解释、不要 Markdown。
字段：
intent: search|detail|play|similar|help
keyword: 片名/演员等搜索词（不含修饰词，最长40字）
category/area/year/language: 用户明确给出的筛选值，没有就空串
quality: hd|4k|空串
sort: latest|hits|score|空串
vod_id/episode/sid: 只有用户给了数字才填，否则 0
confidence: 0~1
missing: 需要澄清的字段名数组
规则：不编造 vod_id；不确定的字段留空并放入 missing；只输出 JSON。`

// BuildMessages 组 prompt；history 只放会话意图摘要，不放卡片与库数据。
func BuildMessages(message string) []llm.Message {
	return BuildMessagesWithHistory(message, nil)
}

// BuildMessagesWithHistory 在 system 与当前问题之间插入最近轮次摘要。
func BuildMessagesWithHistory(message string, history []llm.Message) []llm.Message {
	out := make([]llm.Message, 0, len(history)+2)
	out = append(out, llm.Message{Role: "system", Content: Prompt})
	out = append(out, history...)
	out = append(out, llm.Message{Role: "user", Content: strings.TrimSpace(message)})
	return out
}

// Extract 调用模型解析意图；JSON 非法只重试一次，再失败返回 ErrInvalid。
func Extract(ctx context.Context, client llm.Client, message string) (Intent, error) {
	in, _, err := ExtractResult(ctx, client, message)
	return in, err
}

// ExtractResult 同时返回最后一次模型响应，供调用方记录 token/耗时。
func ExtractResult(ctx context.Context, client llm.Client, message string) (Intent, llm.Result, error) {
	return ExtractResultWithHistory(ctx, client, message, nil)
}

// ExtractResultWithHistory 把最近会话摘要一起送给模型，仍只要求输出意图 JSON。
func ExtractResultWithHistory(ctx context.Context, client llm.Client, message string, history []llm.Message) (Intent, llm.Result, error) {
	if client == nil {
		return Intent{}, llm.Result{}, llmCodeErr(llm.CodeNotConfigured)
	}
	var last llm.Result
	for attempt := 0; attempt < 2; attempt++ {
		res, err := client.Chat(ctx, llm.ChatRequest{
			Messages:       BuildMessagesWithHistory(message, history),
			Temperature:    0,
			MaxTokens:      400,
			ResponseFormat: "json_object",
		})
		if err != nil {
			return Intent{}, llm.Result{}, err
		}
		last = res
		in, perr := Parse(res.Text)
		if perr == nil {
			return in, res, nil
		}
		if attempt == 1 {
			return Intent{}, last, ErrInvalid
		}
	}
	return Intent{}, last, ErrInvalid
}

func llmCodeErr(code string) error {
	return &llm.Error{Code: code, Vendor: "none", Message: "模型未配置"}
}

// Parse 剥掉围栏并校验输出；未知 intent/越界数值一律判非法。
func Parse(raw string) (Intent, error) {
	body := stripFence(raw)
	if !json.Valid([]byte(body)) {
		return Intent{}, ErrInvalid
	}
	var in Intent
	if err := json.Unmarshal([]byte(body), &in); err != nil {
		return Intent{}, ErrInvalid
	}
	normalize(&in)
	if !allowedIntent(in.Intent) {
		return Intent{}, ErrInvalid
	}
	if in.VodID < 0 || in.Episode < 0 || in.Sid < 0 {
		return Intent{}, ErrInvalid
	}
	if in.Confidence < 0 {
		in.Confidence = 0
	}
	if in.Confidence > 1 {
		in.Confidence = 1
	}
	return in, nil
}

func stripFence(s string) string {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "```") {
		return s
	}
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(strings.TrimSpace(s), "```")
	return strings.TrimSpace(s)
}

func normalize(in *Intent) {
	in.Intent = strings.ToLower(strings.TrimSpace(in.Intent))
	in.Keyword = clip(in.Keyword, 40)
	in.Category = clip(in.Category, 20)
	in.Area = clip(in.Area, 20)
	in.Year = clip(in.Year, 10)
	in.Language = clip(in.Language, 10)
	in.Quality = strings.ToLower(clip(in.Quality, 8))
	in.Sort = strings.ToLower(clip(in.Sort, 10))
	if in.Sort != "latest" && in.Sort != "hits" && in.Sort != "score" {
		in.Sort = ""
	}
	if len(in.Missing) > 8 {
		in.Missing = in.Missing[:8]
	}
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len([]rune(s)) <= n {
		return s
	}
	return string([]rune(s)[:n])
}
