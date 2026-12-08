package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"log/slog"

	"github.com/RemotePinee/starveil-server/internal/assistant/intent"
	"github.com/RemotePinee/starveil-server/internal/assistant/kb"
	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
	"github.com/RemotePinee/starveil-server/internal/assistant/skill"
	"github.com/RemotePinee/starveil-server/internal/assistant/websearch"
)

// ErrInvalidInput 是用户输入本身不合法；handler 回 error 事件。
var ErrInvalidInput = errors.New("assistant: 输入不合法")

// Quota 是额度存储抽象（生产实现是 Redis 滑动窗口）。
type Quota interface {
	Available() bool
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error)
}

// Service 编排一次 C 端或后台问答。
type Service struct {
	Model    Model
	Quota    Quota
	Settings Settings
	Searcher Searcher
	Usage    UsageStore
	Sessions SessionStore
	// KB 是后台助手的知识库（内嵌 docs/data/*.md）；加载失败为 nil。
	KB *kb.KB
	// Skills 是后台助手可调用的运维技能注册表；wiring 层注入只读 OpsData 后激活全部技能。
	Skills *skill.Registry
	// WebSearch 是可选的联网搜索能力；未配置或后台关闭时自动隐藏工具，退回纯站内检索。
	WebSearch websearch.Searcher
	Now       func() time.Time

	streamMu sync.Mutex
	streams  map[string]int // ip -> 当前并发流
	global   atomic.Int32
}

const (
	maxStreamsPerIP  = 2
	maxStreamsGlobal = 64
	modelBudget      = 13 * time.Second
	agentBudget      = 38 * time.Second
	maxMessageRunes  = 300
	maxHistoryRunes  = 4000
)

// New 构造服务；Now 为空时用 time.Now。
func New(m Model, q Quota, st Settings, se Searcher, us UsageStore, sess SessionStore) *Service {
	handbook := loadKB()
	return &Service{
		Model: m, Quota: q, Settings: st, Searcher: se, Usage: us, Sessions: sess,
		KB: handbook, Skills: skill.Default(handbook),
		Now: time.Now, streams: make(map[string]int),
	}
}

// SetOpsData 挂载后台只读运维技能数据源。
func (s *Service) SetOpsData(ops skill.OpsData) {
	s.Skills = skill.WithOps(s.KB, ops)
}

// AllowWishlist 对求片接口做单 IP 每日频控（默认 30 次/24h），防刷库污染榜单。
func (s *Service) AllowWishlist(ctx context.Context, ip string) bool {
	if s.Quota == nil || !s.Quota.Available() || ip == "" {
		return true
	}
	ok, _, err := s.Quota.Allow(ctx, "assistant:wishlist:ip:"+ip, 30, 24*time.Hour)
	if err != nil {
		return true
	}
	return ok
}

func loadKB() *kb.KB {
	k, err := kb.Load()
	if err != nil {
		return nil
	}
	return k
}

// Acquire 为一次请求占用一个流名额；返回的 release 必须 defer 调用。
func (s *Service) Acquire(ip string) (func(), bool) {
	if s.global.Add(1) > maxStreamsGlobal {
		s.global.Add(-1)
		return func() {}, false
	}
	s.streamMu.Lock()
	if s.streams[ip] >= maxStreamsPerIP {
		s.streamMu.Unlock()
		s.global.Add(-1)
		return func() {}, false
	}
	s.streams[ip]++
	s.streamMu.Unlock()
	return func() {
		s.streamMu.Lock()
		if s.streams[ip] > 1 {
			s.streams[ip]--
		} else {
			delete(s.streams, ip)
		}
		s.streamMu.Unlock()
		s.global.Add(-1)
	}, true
}

// Chat 执行一次 C 端问答：未降级且支持 Streamer + CatalogAgentSearcher 时走真 Agent Loop，
// 否则走语义/关键词兜底路径，并按平台（web / android / ios）规范化卡片可用性与短剧提示。
func (s *Service) Chat(ctx context.Context, in ChatInput, emit func(Event)) error {
	msg := strings.TrimSpace(in.Message)
	if msg == "" || len([]rune(msg)) > maxMessageRunes {
		return ErrInvalidInput
	}
	tier := s.tierOf(in)
	platform := normalizePlatform(in.Platform)
	window := time.Duration(s.settingInt("assistant.quota.window_hours", 24, 1, 168)) * time.Hour

	degraded, reason := s.resolveChatDegrade(ctx, tier, in, window)
	history := s.loadHistory(ctx, tier, in)
	if !degraded {
		attempted, handled := s.tryCAgent(ctx, in, tier, msg, history, emit)
		if handled {
			return nil
		}
		if attempted {
			// Agent 执行失败时降级到关键词检索，避免用户看到空响应
			degraded, reason = true, DegradeModel
		}
	}

	in2, modelFailed := s.understand(ctx, in, tier, degraded, history)
	if modelFailed && !degraded {
		degraded, reason = true, DegradeModel
	}

	emit(Event{Type: "meta", Tier: tier, Degraded: degraded, DegradedReason: reason})
	cards, total := s.search(ctx, in2)
	if len(cards) > 0 {
		s.maybeRerank(ctx, in2, in, tier, cards)
	}
	maxCards := s.settingInt("assistant.max_cards", 6, 1, 12)
	webFilter := s.settingInt("assistant.web_shortplay_filter", 0, 0, 1) == 1
	cards = normalizeCardsForPlatform(cards, platform, webFilter, maxCards)

	emit(Event{Type: "delta", Text: answerText(in2, len(cards), total, degraded, reason)})
	if len(cards) > 0 {
		emit(Event{Type: "cards", Cards: cards})
	}
	emit(Event{Type: "done"})
	s.saveSession(ctx, in, msg, in2, history, tier)
	return nil
}

func (s *Service) resolveChatDegrade(ctx context.Context, tier string, in ChatInput, window time.Duration) (bool, string) {
	degraded, reason := s.checkQuota(ctx, tier, in, window)
	if !degraded && s.Model.Client == nil {
		degraded, reason = true, DegradeModel
	}
	if tier == TierGuest {
		if !degraded {
			reason = DegradeGuest
		}
		degraded = true
	}
	return degraded, reason
}

func (s *Service) tryCAgent(ctx context.Context, in ChatInput, tier, msg string, history []Turn, emit func(Event)) (bool, bool) {
	streamer, ok := s.Model.Client.(llm.Streamer)
	if !ok {
		return false, false
	}
	if _, isCatalogAgent := s.Searcher.(CatalogAgentSearcher); !isCatalogAgent {
		return false, false
	}
	emit(Event{Type: "meta", Tier: tier, Degraded: false})
	answer, cards, agentOK := s.runCAgent(ctx, in, tier, history, streamer, emit)
	if !agentOK {
		return true, false
	}
	if len(cards) > 0 {
		emit(Event{Type: "cards", Cards: cards})
	}
	emit(Event{Type: "done"})
	s.saveAgentSession(ctx, in, msg, answer, history, tier)
	return true, true
}

// normalizePlatform 归一客户端平台。iOS 与 Android 同属原生端：短剧可播、卡片可带播放入口，
// 因此不能并进 web——web 侧才有短剧过滤与「仅限 App 观看」。
func normalizePlatform(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "android", "app":
		return "android"
	case "ios", "iphone", "ipad":
		return "ios"
	default:
		return "web"
	}
}

func normalizeCardsForPlatform(cards []Card, platform string, webFilter bool, maxCards int) []Card {
	if len(cards) == 0 {
		return nil
	}
	out := make([]Card, 0, len(cards))
	for _, c := range cards {
		if c.Availability == AvailabilityUnlisted || c.VodID <= 0 {
			c.Availability = AvailabilityUnlisted
			c.HasPlay = false
			out = append(out, c)
		} else if platform == "web" && c.IsShortPlay {
			if webFilter {
				continue
			}
			c.Availability = AvailabilityAppOnly
			c.HasPlay = false
			out = append(out, c)
		} else {
			if c.Availability == "" {
				c.Availability = AvailabilityPlayable
			}
			out = append(out, c)
		}
		if maxCards > 0 && len(out) >= maxCards {
			break
		}
	}
	return out
}

func (s *Service) tierOf(in ChatInput) string {
	if in.AccountID <= 0 {
		return TierGuest
	}
	if in.Member {
		return TierMember
	}
	return TierUser
}

func (s *Service) checkQuota(ctx context.Context, tier string, in ChatInput, window time.Duration) (bool, string) {
	if s.Quota == nil || !s.Quota.Available() {
		return true, DegradeRedis
	}
	ipLimit := s.settingInt("assistant.quota.guest.ip_daily", 20, 1, 100000)
	key := "assistant:quota:guest:ip:" + in.IP
	if tier != TierGuest {
		ipLimit = s.settingInt("assistant.quota.user.ip_daily", 200, 1, 100000)
		acctLimit := s.settingInt("assistant.quota.user.account_daily", 50, 1, 100000)
		if tier == TierMember {
			ipLimit = s.settingInt("assistant.quota.member.ip_daily", 200, 1, 100000)
			acctLimit = s.settingInt("assistant.quota.member.account_daily", 50, 1, 100000)
		}
		acctKey := "assistant:quota:" + tier + ":acct:" + itoa(in.AccountID)
		ok, _, err := s.Quota.Allow(ctx, acctKey, acctLimit, window)
		if err != nil {
			return true, DegradeRedis
		}
		if !ok {
			return true, DegradeQuota
		}
		key = "assistant:quota:" + tier + ":ip:" + in.IP
	}
	ok, _, err := s.Quota.Allow(ctx, key, ipLimit, window)
	if err != nil {
		return true, DegradeRedis
	}
	if !ok {
		return true, DegradeQuota
	}
	return false, ""
}

func (s *Service) understand(ctx context.Context, in ChatInput, tier string, degraded bool, history []Turn) (intent.Intent, bool) {
	if degraded || s.Model.Client == nil {
		return fallbackIntent(in.Message), false
	}
	timeout := time.Duration(s.settingInt("assistant.response_timeout_ms", 15000, 1000, 15000)) * time.Millisecond
	if timeout > modelBudget {
		timeout = modelBudget
	}
	mctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := s.Now()
	in2, res, err := intent.ExtractResultWithHistory(mctx, s.Model.Client, in.Message, historyMessages(history))
	latency := int(s.Now().Sub(start).Milliseconds())
	if err != nil {
		slog.Warn("助手意图解析失败，降级为关键词搜索",
			"tier", tier, "latency_ms", latency, "err", err.Error())
		return fallbackIntent(in.Message), true
	}
	s.recordUsage(ctx, UsageRecord{
		Caller: "c_end", CallType: "intent", Tier: tier,
		SessionID: sessionDigest(in.SessionID), RequestID: in.RequestID,
		Provider: s.Model.Provider, Model: s.Model.Model,
		InputTokens: res.Usage.InputTokens, OutputTokens: res.Usage.OutputTokens,
		LatencyMS: latency, TTFBMS: res.TTFB, FinishReason: string(res.FinishReason), At: s.Now(),
	})
	return in2, false
}

func (s *Service) search(ctx context.Context, in intent.Intent) ([]Card, int) {
	if s.Searcher == nil {
		return nil, 0
	}
	limit := s.settingInt("assistant.rerank.max_candidates", 8, 1, 20)
	cards, err := s.Searcher.Search(ctx, in, limit)
	if err != nil {
		return nil, 0
	}
	return cards, len(cards)
}

func (s *Service) maybeRerank(ctx context.Context, in intent.Intent, chat ChatInput, tier string, cards []Card) {
	if s.settingEnabled("assistant.rerank.enabled") {
		s.rerank(ctx, in, chat, tier, cards)
	}
}

func (s *Service) recordUsage(ctx context.Context, u UsageRecord) {
	if s.Usage == nil {
		return
	}
	_ = s.Usage.RecordUsage(ctx, u)
}

func (s *Service) settingEnabled(key string) bool {
	return s.settingInt(key, 0, 0, 1) == 1
}

func (s *Service) settingInt(key string, def, min, max int) int {
	if s.Settings == nil {
		return def
	}
	v, err := s.Settings.SettingInt(context.Background(), key, def)
	if err != nil || v < min {
		return def
	}
	if v > max {
		return max
	}
	return v
}

func fallbackIntent(msg string) intent.Intent {
	kw := keywordFallback(msg)
	return intent.Intent{Intent: "search", Keyword: kw, Confidence: 1}
}

func keywordFallback(msg string) string {
	clean := strings.TrimSpace(msg)
	for _, noise := range []string{
		"帮我找", "给我找", "找一下", "找一部", "找点", "想看", "推荐",
		"高分", "好看的", "有没有", "类似", "主演", "导演", "演的", "拍的",
		"的剧", "的电影", "电影", "电视剧",
	} {
		clean = strings.ReplaceAll(clean, noise, " ")
	}
	clean = strings.Join(strings.Fields(clean), " ")
	if clean == "" {
		clean = strings.TrimSpace(msg)
	}
	return truncRunes(clean, 20)
}

func answerText(in intent.Intent, n, total int, degraded bool, reason string) string {
	if in.Intent == "help" || !hasSearchCriteria(in) {
		return "可以告诉我片名、演员、导演或年份，我来帮你找片。"
	}
	if n == 0 {
		return "没找到匹配的作品，换个片名、演员或关键词试试。"
	}
	if degraded {
		if lead := degradedAnswerText(n, reason); lead != "" {
			return lead
		}
	}
	suffix := "："
	if n > 1 {
		suffix = "，先看这几部："
	}
	return "找到 " + itoa(int64(total)) + " 部相关作品" + suffix
}

func hasSearchCriteria(in intent.Intent) bool {
	if in.VodID > 0 {
		return true
	}
	for _, s := range []string{in.Keyword, in.Actor, in.Director, in.Category, in.Area, in.Year, in.Language} {
		if strings.TrimSpace(s) != "" {
			return true
		}
	}
	return false
}

func degradedAnswerText(n int, reason string) string {
	unit := "几部"
	if n == 1 {
		unit = "这部"
	}
	switch reason {
	case DegradeQuota:
		return "今天的智能额度用完了，先按关键词给你找了" + unit + "："
	case DegradeRedis:
		return "智能服务暂时不可用，先按关键词给你找了" + unit + "："
	case DegradeModel:
		return "智能解析暂时不可用，先按关键词给你找了" + unit + "："
	case DegradeGuest:
		return "登录后可使用完整 AI 选片与片库外推荐，先按关键词给你看" + unit + "："
	default:
		return ""
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}
