package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/intent"
	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

// ErrInvalidInput 是用户输入本身不合法；handler 回 error 事件。
var ErrInvalidInput = errors.New("assistant: 输入不合法")

// Quota 是额度存储抽象（生产实现是 Redis 滑动窗口）。
type Quota interface {
	Available() bool
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, time.Duration, error)
}

// Service 编排一次 C 端问答。
type Service struct {
	Model    Model
	Quota    Quota
	Settings Settings
	Searcher Searcher
	Usage    UsageStore
	Sessions SessionStore
	Now      func() time.Time

	streamMu sync.Mutex
	streams  map[string]int // ip -> 当前并发流
	global   atomic.Int32
}

const (
	// maxStreamsPerIP / maxStreamsGlobal 防并发流耗尽 goroutine 与上游配额。
	maxStreamsPerIP  = 2
	maxStreamsGlobal = 64
	// modelBudget 是模型调用预算；总请求 15s，留检索与降级时间。
	modelBudget = 10 * time.Second
	// maxMessageRunes 单条用户消息上限。
	maxMessageRunes = 300
	// maxHistoryRunes 是注入模型的历史摘要预算（约 4000 token），超出丢最旧轮次。
	maxHistoryRunes = 4000
)

// New 构造服务；Now 为空时用 time.Now。
func New(m Model, q Quota, st Settings, se Searcher, us UsageStore, sess SessionStore) *Service {
	return &Service{
		Model: m, Quota: q, Settings: st, Searcher: se, Usage: us, Sessions: sess,
		Now: time.Now, streams: make(map[string]int),
	}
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

// Chat 执行一次问答并通过 emit 发事件；返回错误只表示请求不可处理。
func (s *Service) Chat(ctx context.Context, in ChatInput, emit func(Event)) error {
	msg := strings.TrimSpace(in.Message)
	if msg == "" || len([]rune(msg)) > maxMessageRunes {
		return ErrInvalidInput
	}
	tier := s.tierOf(in)
	window := time.Duration(s.settingInt("assistant.quota.window_hours", 24, 1, 168)) * time.Hour

	degraded, reason := s.checkQuota(ctx, tier, in, window)
	if !degraded && s.Model.Client == nil {
		degraded, reason = true, DegradeModel
	}
	if tier == TierGuest {
		// 游客按口径始终只做单轮关键词搜索。
		if !degraded {
			reason = DegradeGuest
		}
		degraded = true
	}
	history := s.loadHistory(ctx, tier, in)
	in2, modelFailed := s.understand(ctx, in, tier, degraded, history)
	if modelFailed && !degraded {
		degraded, reason = true, DegradeModel
	}

	emit(Event{Type: "meta", Tier: tier, Degraded: degraded, DegradedReason: reason})
	cards, total := s.search(ctx, in2)
	if len(cards) > 0 {
		s.maybeRerank(ctx, in2, in, tier, cards)
	}
	answer := answerText(in2, len(cards), total, degraded, reason)
	emit(Event{Type: "delta", Text: answer})
	if len(cards) > 0 {
		emit(Event{Type: "cards", Cards: cards})
	}
	emit(Event{Type: "done"})
	s.saveSession(ctx, in, msg, in2, history, tier)
	return nil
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

// checkQuota 返回是否降级与原因；Redis 不可用一律 fail-closed。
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

// understand 在未降级时调模型解析意图；失败只降级不报错。
func (s *Service) understand(ctx context.Context, in ChatInput, tier string, degraded bool, history []Turn) (intent.Intent, bool) {
	if degraded || s.Model.Client == nil {
		return intent.Intent{Intent: "search", Keyword: keywordFallback(in.Message), Confidence: 1}, false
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
		return intent.Intent{Intent: "search", Keyword: keywordFallback(in.Message), Confidence: 1}, true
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
	// rerank 默认关闭；只有开启且候选 ≤ 上限才调模型，失败保持原序。
	if s.settingEnabled("assistant.rerank.enabled") {
		s.rerank(ctx, in, chat, tier, cards)
	}
}

// loadHistory 读最近会话并裁剪；Redis 异常按空历史处理（配额已单独 fail-closed）。
func (s *Service) loadHistory(ctx context.Context, tier string, in ChatInput) []Turn {
	if tier == TierGuest || s.Sessions == nil || in.SessionID == "" {
		return nil
	}
	owner, turns, err := s.Sessions.Load(ctx, in.SessionID)
	if err != nil {
		return nil
	}
	if owner != 0 && owner != in.AccountID {
		// 换号/登出后复用同一 cookie：旧账号历史一律丢弃。
		return nil
	}
	return trimHistory(turns, s.settingInt("assistant.session.turns", 20, 1, 100), maxHistoryRunes)
}

// SessionValid 报告当前 cookie 能否继续用于该账号；换号时由 handler 重发 cookie。
func (s *Service) SessionValid(ctx context.Context, accountID int64, sessionID string) bool {
	if accountID <= 0 || s.Sessions == nil || sessionID == "" {
		return true
	}
	owner, _, err := s.Sessions.Load(ctx, sessionID)
	if err != nil {
		return true
	}
	return owner == 0 || owner == accountID
}

func (s *Service) saveSession(ctx context.Context, in ChatInput, msg string, out intent.Intent, history []Turn, tier string) {
	if tier == TierGuest || s.Sessions == nil {
		return
	}
	turns := append(history,
		Turn{Role: "user", Content: msg},
		Turn{Role: "assistant", Content: intentSummary(out)},
	)
	turns = trimHistory(turns, s.settingInt("assistant.session.turns", 20, 1, 100), maxHistoryRunes)
	_ = s.Sessions.Save(ctx, in.SessionID, in.AccountID, turns)
}

// trimHistory 只留最近 maxTurns 轮，且总字符不超过 maxRunes；开头必须是 user。
func trimHistory(turns []Turn, maxTurns, maxRunes int) []Turn {
	if len(turns) > maxTurns {
		turns = turns[len(turns)-maxTurns:]
	}
	total := 0
	for _, t := range turns {
		total += len([]rune(t.Content))
	}
	for len(turns) > 0 && total > maxRunes {
		total -= len([]rune(turns[0].Content))
		turns = turns[1:]
	}
	for len(turns) > 0 && turns[0].Role != "user" {
		turns = turns[1:]
	}
	return turns
}

// historyMessages 把历史转成模型消息；单轮太长时截断，避免一轮挤掉其余轮次。
func historyMessages(turns []Turn) []llm.Message {
	out := make([]llm.Message, 0, len(turns))
	for _, t := range turns {
		if t.Role != "user" && t.Role != "assistant" {
			continue
		}
		c := t.Content
		if r := []rune(c); len(r) > 400 {
			c = string(r[:400])
		}
		out = append(out, llm.Message{Role: t.Role, Content: c})
	}
	return out
}

// intentSummary 存进会话的是意图摘要而不是完整回答，控制 token 且不含卡片。
func intentSummary(in intent.Intent) string {
	return "intent=" + in.Intent + "; keyword=" + in.Keyword +
		"; category=" + in.Category + "; area=" + in.Area + "; year=" + in.Year +
		"; language=" + in.Language + "; quality=" + in.Quality
}

// sessionDigest 是成本表里的会话指纹：sha256 前 32 hex，不落原始 cookie。
func sessionDigest(id string) string {
	if id == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(id))
	return hex.EncodeToString(sum[:])[:32]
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

func keywordFallback(msg string) string {
	msg = strings.TrimSpace(msg)
	if r := []rune(msg); len(r) > 20 {
		return string(r[:20])
	}
	return msg
}

func answerText(in intent.Intent, n, total int, degraded bool, reason string) string {
	if in.Intent == "help" || strings.TrimSpace(in.Keyword) == "" {
		return "可以告诉我片名、年份或地区，我来帮你找片。"
	}
	if n == 0 {
		return "没找到匹配的作品，换个片名或关键词试试。"
	}
	text := "找到 " + itoa(int64(total)) + " 部相关作品，先看这几部："
	if degraded {
		switch reason {
		case DegradeQuota:
			text = "今天的智能额度用完了，先按关键词给你找了几部："
		case DegradeRedis:
			text = "智能服务暂时不可用，先按关键词给你找了几部："
		case DegradeModel:
			text = "智能解析暂时不可用，先按关键词给你找了几部："
		case DegradeGuest:
			text = "登录后可以使用更聪明的找片，先按关键词给你看几部："
		}
	}
	return text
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
