// Package app 编排 C 端与后台 AI 助手：配额 → 会话 → Agent 工具推理 / 降级 → 流式事件。
package app

import (
	"context"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/intent"
	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
	"github.com/RemotePinee/starveil-server/internal/assistant/skill"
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

// 卡片可用性状态：端上据此决定播放、引导 App 还是求片。
const (
	AvailabilityPlayable = "playable"
	AvailabilityAppOnly  = "app_only"
	AvailabilityUnlisted = "unlisted"
)

// Card 是结果卡片；字段对齐客户端 VOD 命名，兼容老端同时支持短剧与未收录状态。
type Card struct {
	VodID        int    `json:"vod_id"`
	VodName      string `json:"vod_name"`
	VodPic       string `json:"vod_pic"`
	VodPicSlide  string `json:"vod_pic_slide"`
	VodYear      string `json:"vod_year"`
	VodArea      string `json:"vod_area"`
	TypeName     string `json:"type_name"`
	VodBlurb     string `json:"vod_blurb"`
	VodScore     string `json:"vod_score"`
	VodRemarks   string `json:"vod_remarks,omitempty"`
	URLCount     int    `json:"url_count"`
	IsShortPlay  bool   `json:"is_shortplay,omitempty"`
	Availability string `json:"availability,omitempty"`
	PlaySID      int    `json:"-"`
	PlayEpisode  int    `json:"-"`
	HasPlay      bool   `json:"-"`
	Reason       string `json:"reason"`
}

// PlayTarget 是卡片可播目标；没有可播线路或 Web 不可播短剧时 handler 输出 null。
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
	Step           string `json:"step,omitempty"`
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
	Platform  string // "web" | "android" | "ios"
	Message   string
	SessionID string
	RequestID string
}

// AdminInput 是后台一次问答。
type AdminInput struct {
	AdminID   int64
	RequestID string
	Mode      string // "auto" | "kb" | "agent"
	History   []Turn
	Message   string
}

// CategorySummary 是给 Agent 看的精简分类项（标明长视频或短剧）。
type CategorySummary struct {
	ID          int
	Name        string
	ParentName  string
	IsShortPlay bool
}

// Settings 读后台配置；实现由 mysql 适配器提供。
type Settings interface {
	SettingInt(ctx context.Context, key string, def int) (int, error)
}

// Searcher 是数据库检索；不依赖模型。
type Searcher interface {
	Search(ctx context.Context, in intent.Intent, limit int) ([]Card, error)
}

// CatalogAgentSearcher 扩展 Searcher，供 C 端 ReAct Agent 做分类感知、相似推荐与短剧识别。
type CatalogAgentSearcher interface {
	Searcher
	CategoriesSummary(ctx context.Context) ([]CategorySummary, error)
	SearchCatalog(ctx context.Context, in intent.Intent, contentKind string, limit int) ([]Card, error)
	FindSimilar(ctx context.Context, vodID, limit int) ([]Card, error)
	LookupByIDs(ctx context.Context, ids []int) ([]Card, error)
	LookupExact(ctx context.Context, title string) (Card, bool)
}

// UsageStore 记录模型调用成本。
type UsageStore interface {
	RecordUsage(ctx context.Context, u UsageRecord) error
}

// SessionStore 存取会话历史与归属账号；Redis 不可用返回 error。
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

// OpsDataAlias 只是方便 wiring 挂载后台技能数据接口。
type OpsDataAlias = skill.OpsData
