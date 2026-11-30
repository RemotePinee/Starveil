// Package app 编排 C 端助手：配额 → 会话 → 意图 → 检索 → 模板 → 事件。
//
// 模型只做意图解析，回答由模板拼；卡片只来自数据库。
package app

import (
	"context"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/intent"
	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

// 档位：由服务端身份判定，绝不来自客户端参数。
const (
	TierGuest  = "guest"
	TierUser   = "user"
	TierMember = "member"
)

// 降级原因（meta.degraded_reason）。
const (
	DegradeQuota       = "quota_exceeded"
	DegradeRedis       = "redis_unavailable"
	DegradeModel       = "model_unavailable"
	DegradeGuest       = "guest_keyword"
	DegradeTooManyFlow = "too_many_streams"
)

// Card 是结果卡片；字段对齐客户端 VOD 命名，减少二次映射。
type Card struct {
	VodID       int    `json:"vod_id"`
	VodName     string `json:"vod_name"`
	VodPic      string `json:"vod_pic"`
	VodPicSlide string `json:"vod_pic_slide"`
	VodYear     string `json:"vod_year"`
	VodArea     string `json:"vod_area"`
	TypeName    string `json:"type_name"`
	VodBlurb    string `json:"vod_blurb"`
	VodScore    string `json:"vod_score"`
	URLCount    int    `json:"url_count"`
	PlaySID     int    `json:"-"`
	PlayEpisode int    `json:"-"`
	HasPlay     bool   `json:"-"`
	Reason      string `json:"reason"`
}

// PlayTarget 是卡片可播目标；没有可播线路时 handler 输出 null。
type PlayTarget struct {
	SID     int `json:"sid"`
	Episode int `json:"episode"`
}

// Event 是 SSE 事件。
type Event struct {
	Type           string `json:"type"`
	SessionID      string `json:"session_id,omitempty"`
	Tier           string `json:"tier,omitempty"`
	Degraded       bool   `json:"degraded,omitempty"`
	DegradedReason string `json:"degraded_reason,omitempty"`
	Text           string `json:"text,omitempty"`
	Cards          []Card `json:"cards,omitempty"`
	Code           string `json:"code,omitempty"`
	Message        string `json:"message,omitempty"`
}

// Turn 是会话里的一轮。
type Turn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatInput 是 C 端一次请求。
type ChatInput struct {
	AccountID int64
	Member    bool
	IP        string
	Message   string
	SessionID string
	RequestID string
}

// AdminInput 是后台一次问答。
type AdminInput struct {
	AdminID   int64
	RequestID string
	Message   string
}

// Settings 读后台配置；实现由 mysql 适配器提供。
type Settings interface {
	SettingInt(ctx context.Context, key string, def int) (int, error)
}

// Searcher 是数据库检索；不依赖模型。
type Searcher interface {
	Search(ctx context.Context, in intent.Intent, limit int) ([]Card, error)
}

// UsageStore 记录模型调用成本。
type UsageStore interface {
	RecordUsage(ctx context.Context, u UsageRecord) error
}

// SessionStore 存取会话历史与归属账号；Redis 不可用返回 error。
// Load 的 owner 为 0 表示旧格式/未绑定；非 0 且与当前账号不一致时必须丢弃。
type SessionStore interface {
	Load(ctx context.Context, id string) (owner int64, turns []Turn, err error)
	Save(ctx context.Context, id string, owner int64, turns []Turn) error
}

// UsageRecord 是一次模型调用的成本标签。
type UsageRecord struct {
	Caller       string
	AdminID      int64
	CallType     string
	Tier         string
	SessionID    string
	RequestID    string
	Provider     string
	Model        string
	InputTokens  int
	OutputTokens int
	LatencyMS    int
	TTFBMS       int
	FinishReason string
	At           time.Time
}

// Model 是外部模型的可选依赖；nil 表示未配置。
type Model struct {
	Client   llm.Client
	Provider string
	Model    string
}
