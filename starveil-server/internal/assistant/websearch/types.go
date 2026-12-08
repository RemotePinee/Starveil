package websearch

import (
	"context"
	"errors"
	"strings"
	"time"
)

// 设置键（与后台「设置 → AI 助手 → 联网搜索」一一对应）。
const (
	KeyEnabled  = "assistant.web_search.enabled"
	KeyProvider = "assistant.web_search.provider"
	KeyBaseURL  = "assistant.web_search.base_url"
	KeyAPIKey   = "assistant.web_search.api_key" //nolint:gosec // 设置键名，不是凭据

	ProviderBocha   = "bocha"
	ProviderTavily  = "tavily"
	ProviderSerper  = "serper"
	ProviderSearXNG = "searxng"

	defaultBochaURL  = "https://api.bochaai.com/v1/web-search"
	defaultTavilyURL = "https://api.tavily.com/search"
	defaultSerperURL = "https://google.serper.dev/search"

	defaultTimeout   = 6 * time.Second
	defaultCacheTTL  = 30 * time.Second
	defaultLimit     = 5
	maxLimit         = 8
	maxResponseBytes = 1 << 20
	maxSnippetRunes  = 160
)

var (
	// ErrNotConfigured 表示联网搜索未启用或配置不完整。
	ErrNotConfigured = errors.New("assistant: 联网搜索未启用或配置不完整")
	// ErrProviderUnsupported 表示后台填写了不支持的搜索引擎标识。
	ErrProviderUnsupported = errors.New("assistant: 不支持的联网搜索引擎")
	// ErrRequestFailed 表示上游搜索引擎请求失败或返回异常状态。
	ErrRequestFailed = errors.New("assistant: 联网搜索请求失败")
)

// Config 是解析后的联网搜索生效配置。
type Config struct {
	Enabled  bool
	Provider string
	Endpoint string
	APIKey   string
}

// Result 是归一化后的单条网页搜索结果。
type Result struct {
	Title   string
	URL     string
	Snippet string
}

// Searcher 是面向 Agent 层的联网搜索抽象。
type Searcher interface {
	Available(ctx context.Context) bool
	Search(ctx context.Context, query string, limit int) ([]Result, error)
}

// NormalizeProvider 规范化搜索引擎标识；空或未知返回空串。
func NormalizeProvider(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case ProviderBocha:
		return ProviderBocha
	case ProviderTavily:
		return ProviderTavily
	case ProviderSerper:
		return ProviderSerper
	case ProviderSearXNG:
		return ProviderSearXNG
	default:
		return ""
	}
}

func defaultEndpoint(provider string) string {
	switch provider {
	case ProviderBocha:
		return defaultBochaURL
	case ProviderTavily:
		return defaultTavilyURL
	case ProviderSerper:
		return defaultSerperURL
	default:
		return ""
	}
}

func clampLimit(n int) int {
	if n <= 0 {
		return defaultLimit
	}
	if n > maxLimit {
		return maxLimit
	}
	return n
}

func cleanText(s string, maxRunes int) string {
	fields := strings.Fields(strings.TrimSpace(s))
	joined := strings.Join(fields, " ")
	runes := []rune(joined)
	if len(runes) <= maxRunes {
		return joined
	}
	return string(runes[:maxRunes]) + "…"
}
