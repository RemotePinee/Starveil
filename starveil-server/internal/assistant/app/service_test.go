package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/intent"
	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
)

type fakeSettings map[string]int

func (f fakeSettings) SettingInt(_ context.Context, key string, def int) (int, error) {
	if v, ok := f[key]; ok {
		return v, nil
	}
	return def, nil
}

type fakeQuota struct {
	available bool
	allow     bool
	err       error
	calls     []string
}

func (f *fakeQuota) Available() bool { return f.available }
func (f *fakeQuota) Allow(_ context.Context, key string, _ int, _ time.Duration) (bool, time.Duration, error) {
	f.calls = append(f.calls, key)
	return f.allow, 0, f.err
}

type fakeSearcher struct {
	cards []Card
	got   intent.Intent
}

func (f *fakeSearcher) Search(_ context.Context, in intent.Intent, _ int) ([]Card, error) {
	f.got = in
	return f.cards, nil
}

type fakeUsage struct{ records []UsageRecord }

func (f *fakeUsage) RecordUsage(_ context.Context, u UsageRecord) error {
	f.records = append(f.records, u)
	return nil
}

type fakeSessions struct {
	owner int64
	turns []Turn
	saved bool
}

func (f *fakeSessions) Load(context.Context, string) (int64, []Turn, error) {
	return f.owner, f.turns, nil
}

func (f *fakeSessions) Save(_ context.Context, _ string, owner int64, t []Turn) error {
	f.owner = owner
	f.turns = t
	f.saved = true
	return nil
}

// fakeModel 记录请求；reply 为空时返回 ctx 错误，用于取消/故障用例。
type fakeModel struct {
	calls []llm.ChatRequest
	text  string
	err   error
	block bool
}

func (f *fakeModel) Chat(ctx context.Context, req llm.ChatRequest) (llm.Result, error) {
	f.calls = append(f.calls, req)
	if f.block {
		<-ctx.Done()
		return llm.Result{}, ctx.Err()
	}
	if f.err != nil {
		return llm.Result{}, f.err
	}
	return llm.Result{Text: f.text, FinishReason: llm.FinishStop, Usage: llm.Usage{InputTokens: 11, OutputTokens: 7}}, nil
}

func collect(t *testing.T, s *Service, in ChatInput) ([]Event, error) {
	t.Helper()
	var evs []Event
	err := s.Chat(context.Background(), in, func(e Event) { evs = append(evs, e) })
	return evs, err
}

func newSvc(m Model, q Quota, st Settings, se Searcher, us UsageStore, sess SessionStore) *Service {
	s := New(m, q, st, se, us, sess)
	s.Now = func() time.Time { return time.Unix(1700000000, 0) }
	return s
}

const intentJSON = `{"intent":"search","keyword":"繁花","confidence":0.9}`

func TestGuestAlwaysKeywordAndNoModel(t *testing.T) {
	se := &fakeSearcher{cards: []Card{{VodID: 1, VodName: "繁花"}}}
	m := &fakeModel{text: intentJSON}
	s := newSvc(Model{Client: m, Provider: "x", Model: "m1"}, &fakeQuota{available: true, allow: true},
		fakeSettings{}, se, &fakeUsage{}, &fakeSessions{})
	evs, err := collect(t, s, ChatInput{IP: "1.1.1.1", Message: "找繁花"})
	if err != nil {
		t.Fatal(err)
	}
	if len(m.calls) != 0 {
		t.Fatalf("guest must not call model, got %d", len(m.calls))
	}
	meta := evs[0]
	if meta.Type != "meta" || meta.Tier != TierGuest || !meta.Degraded || meta.DegradedReason != DegradeGuest {
		t.Fatalf("meta = %+v", meta)
	}
	if evs[len(evs)-1].Type != "done" {
		t.Fatalf("last = %+v", evs[len(evs)-1])
	}
}

func TestQuotaExceededDegradesBeforeModel(t *testing.T) {
	m := &fakeModel{text: intentJSON}
	se := &fakeSearcher{}
	s := newSvc(Model{Client: m}, &fakeQuota{available: true, allow: false}, fakeSettings{}, se, &fakeUsage{}, &fakeSessions{})
	evs, _ := collect(t, s, ChatInput{AccountID: 7, IP: "1.1.1.1", Message: "找繁花"})
	if len(m.calls) != 0 {
		t.Fatalf("quota exceeded must not call model")
	}
	if !evs[0].Degraded || evs[0].DegradedReason != DegradeQuota {
		t.Fatalf("meta = %+v", evs[0])
	}
	if se.got.Keyword != "找繁花" && se.got.Keyword != "繁花" {
		t.Fatalf("fallback keyword = %q", se.got.Keyword)
	}
}

func TestRedisDownIsFailClosed(t *testing.T) {
	m := &fakeModel{text: intentJSON}
	se := &fakeSearcher{}
	s := newSvc(Model{Client: m}, nil, fakeSettings{}, se, &fakeUsage{}, nil)
	evs, _ := collect(t, s, ChatInput{AccountID: 9, Member: true, IP: "1.1.1.1", Message: "找繁花"})
	if len(m.calls) != 0 {
		t.Fatal("redis down must not call model")
	}
	if evs[0].DegradedReason != DegradeRedis {
		t.Fatalf("meta = %+v", evs[0])
	}
	if evs[0].Tier != TierMember {
		t.Fatalf("tier = %s", evs[0].Tier)
	}
}

func TestModelFailureDegradesWithKeyword(t *testing.T) {
	m := &fakeModel{err: errors.New("upstream 500")}
	se := &fakeSearcher{}
	s := newSvc(Model{Client: m}, &fakeQuota{available: true, allow: true}, fakeSettings{}, se, &fakeUsage{}, &fakeSessions{})
	evs, _ := collect(t, s, ChatInput{AccountID: 7, IP: "2.2.2.2", Message: "2024 悬疑"})
	if evs[0].DegradedReason != DegradeModel {
		t.Fatalf("meta = %+v", evs[0])
	}
	if se.got.Keyword == "" {
		t.Fatal("search must run with fallback keyword")
	}
}

func TestModelGetsNoCardsNoSecrets(t *testing.T) {
	m := &fakeModel{text: intentJSON}
	us := &fakeUsage{}
	s := newSvc(Model{Client: m, Provider: "openai", Model: "gpt-test"},
		&fakeQuota{available: true, allow: true}, fakeSettings{}, &fakeSearcher{}, us, &fakeSessions{})
	evs, err := collect(t, s, ChatInput{AccountID: 7, Member: true, IP: "3.3.3.3", Message: "找繁花"})
	if err != nil {
		t.Fatal(err)
	}
	if evs[0].Tier != TierMember || evs[0].Degraded {
		t.Fatalf("meta = %+v", evs[0])
	}
	msg := m.calls[0].Messages[len(m.calls[0].Messages)-1].Content
	if !strings.Contains(msg, "找繁花") {
		t.Fatalf("model input = %q", msg)
	}
	for _, forbidden := range []string{"vod_pic", "assistant_usage", "ASSISTANT_LLM_API_KEY", "setting"} {
		if strings.Contains(msg, forbidden) {
			t.Fatalf("model prompt leaked %q", forbidden)
		}
	}
	if len(us.records) != 1 || us.records[0].Caller != "c_end" || us.records[0].Tier != TierMember {
		t.Fatalf("usage = %+v", us.records)
	}
	if us.records[0].InputTokens != 11 || us.records[0].OutputTokens != 7 {
		t.Fatalf("usage tokens = %+v", us.records[0])
	}
}

func TestStreamCancelPropagatesToModel(t *testing.T) {
	m := &fakeModel{block: true}
	s := newSvc(Model{Client: m}, &fakeQuota{available: true, allow: true}, fakeSettings{}, &fakeSearcher{}, &fakeUsage{}, &fakeSessions{})
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	var evs []Event
	err := s.Chat(ctx, ChatInput{AccountID: 7, IP: "4.4.4.4", Message: "找繁花"}, func(e Event) { evs = append(evs, e) })
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) == 0 || evs[0].DegradedReason != DegradeModel {
		t.Fatalf("events = %+v", evs)
	}
}

func TestStreamLimitPerIP(t *testing.T) {
	s := newSvc(Model{}, nil, nil, nil, nil, nil)
	r1, ok1 := s.Acquire("9.9.9.9")
	r2, ok2 := s.Acquire("9.9.9.9")
	if !ok1 || !ok2 {
		t.Fatal("first two streams must pass")
	}
	if _, ok := s.Acquire("9.9.9.9"); ok {
		t.Fatal("third stream on same IP must be rejected")
	}
	r1()
	if _, ok := s.Acquire("9.9.9.9"); !ok {
		t.Fatal("released slot must be reusable")
	}
	r2()
}

func TestInvalidMessage(t *testing.T) {
	s := newSvc(Model{}, nil, nil, nil, nil, nil)
	if err := s.Chat(context.Background(), ChatInput{Message: "   "}, func(Event) {}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("err = %v", err)
	}
}

func TestAdminAnswerDisabledAndMetered(t *testing.T) {
	m := &fakeModel{text: "ok"}
	off := newSvc(Model{Client: m}, nil, fakeSettings{"assistant.admin.model_enabled": 0}, nil, &fakeUsage{}, nil)
	// 关掉后台模型后不再报错：改走知识库，返回手册片段且不调用模型
	kbAns, kbErr := off.AdminAnswer(context.Background(), AdminInput{Message: "怎么添加采集源"})
	if kbErr != nil {
		t.Fatalf("off err = %v", kbErr)
	}
	if kbAns.Text == "" || len(kbAns.Sources) == 0 {
		t.Fatalf("关模型时应返回知识库结果: %+v", kbAns)
	}
	if len(m.calls) != 0 {
		t.Fatalf("关模型时不应调用模型: %d 次", len(m.calls))
	}
	us := &fakeUsage{}
	on := newSvc(Model{Client: m, Provider: "p", Model: "mm"}, nil, fakeSettings{}, nil, us, nil)
	ans, err := on.AdminAnswer(context.Background(), AdminInput{AdminID: 42, RequestID: "rid-1", Message: "帮我写个活动文案"})
	if err != nil || ans.Text != "ok" {
		t.Fatalf("ans=%+v err=%v", ans, err)
	}
	if len(us.records) != 1 || us.records[0].Caller != "admin" || us.records[0].CallType != "admin_help" {
		t.Fatalf("usage = %+v", us.records)
	}
	if us.records[0].AdminID != 42 || us.records[0].RequestID != "rid-1" {
		t.Fatalf("audit fields = %+v", us.records[0])
	}
}

func TestAdminPromptCoversAllowlistOnly(t *testing.T) {
	settings := fakeSettings{}
	specs := adminSettingSpecs()
	for _, sp := range specs {
		settings[sp.Key] = sp.Default
	}
	m := &fakeModel{text: "ok"}
	us := &fakeUsage{}
	s := newSvc(Model{Client: m}, nil, settings, nil, us, nil)
	if _, err := s.AdminAnswer(context.Background(), AdminInput{Message: "怎么调额度"}); err != nil {
		t.Fatal(err)
	}
	sys := m.calls[0].Messages[0].Content
	if len(specs) != 14 {
		t.Fatalf("allowlist = %d, want 14", len(specs))
	}
	for _, sp := range specs {
		if !strings.Contains(sys, sp.Key) {
			t.Fatalf("prompt missing key %s", sp.Key)
		}
		if !strings.Contains(sys, fmt.Sprintf("- %s = %d", sp.Key, sp.Default)) {
			t.Fatalf("prompt missing value of %s", sp.Key)
		}
	}
	for _, forbidden := range []string{"assistant_usage", "client_event", "CREATE TABLE", "SELECT ", "ASSISTANT_LLM", "API_KEY"} {
		if strings.Contains(sys, forbidden) {
			t.Fatalf("prompt leaked %q", forbidden)
		}
	}
}

var _ = sync.WaitGroup{}

func TestSessionHistoryInjectedAndTrimmed(t *testing.T) {
	var turns []Turn
	for i := 0; i < 30; i++ {
		turns = append(turns,
			Turn{Role: "user", Content: strings.Repeat("u", 300)},
			Turn{Role: "assistant", Content: strings.Repeat("a", 300)},
		)
	}
	sess := &fakeSessions{owner: 7, turns: turns}
	m := &fakeModel{text: intentJSON}
	se := &fakeSearcher{}
	svc := newSvc(Model{Client: m}, &fakeQuota{available: true, allow: true},
		fakeSettings{"assistant.session.turns": 20}, se, &fakeUsage{}, sess)
	if _, err := collect(t, svc, ChatInput{AccountID: 7, IP: "5.5.5.5", Message: "那去年的呢", SessionID: "sess-1"}); err != nil {
		t.Fatal(err)
	}
	msgs := m.calls[0].Messages
	history := msgs[1 : len(msgs)-1]
	if len(history) == 0 || len(history) > 20 {
		t.Fatalf("history len = %d", len(history))
	}
	total := 0
	for _, msg := range history {
		total += len([]rune(msg.Content))
		if msg.Role != "user" && msg.Role != "assistant" {
			t.Fatalf("role = %q", msg.Role)
		}
	}
	if total > maxHistoryRunes {
		t.Fatalf("history runes = %d, want <= %d", total, maxHistoryRunes)
	}
	if history[0].Role != "user" {
		t.Fatalf("history must start with user, got %q", history[0].Role)
	}
	if history[len(history)-1].Role != "assistant" {
		t.Fatalf("history must end with assistant, got %q", history[len(history)-1].Role)
	}
	if sess.saved {
		last := sess.turns[len(sess.turns)-1]
		if last.Role != "assistant" || !strings.Contains(last.Content, "intent=") {
			t.Fatalf("saved assistant turn = %+v", last)
		}
		if strings.Contains(last.Content, "找到") {
			t.Fatalf("session must store intent summary, not full answer: %q", last.Content)
		}
	}
}

func TestUsageSessionIsDigested(t *testing.T) {
	us := &fakeUsage{}
	m := &fakeModel{text: intentJSON}
	svc := newSvc(Model{Client: m}, &fakeQuota{available: true, allow: true}, fakeSettings{}, &fakeSearcher{}, us, &fakeSessions{})
	if _, err := collect(t, svc, ChatInput{AccountID: 7, IP: "6.6.6.6", Message: "找繁花", SessionID: "raw-cookie-value"}); err != nil {
		t.Fatal(err)
	}
	if len(us.records) == 0 {
		t.Fatal("no usage recorded")
	}
	got := us.records[0].SessionID
	if got == "raw-cookie-value" || got != sessionDigest("raw-cookie-value") || len(got) != 32 {
		t.Fatalf("session digest = %q", got)
	}
}

func TestSessionOwnerMismatchDropsHistory(t *testing.T) {
	sess := &fakeSessions{owner: 1, turns: []Turn{
		{Role: "user", Content: "SECRET-A"},
		{Role: "assistant", Content: "intent=search; keyword=secret"},
	}}
	m := &fakeModel{text: intentJSON}
	svc := newSvc(Model{Client: m}, &fakeQuota{available: true, allow: true}, fakeSettings{}, &fakeSearcher{}, &fakeUsage{}, sess)
	if _, err := collect(t, svc, ChatInput{AccountID: 2, IP: "7.7.7.7", Message: "找繁花", SessionID: "same-cookie"}); err != nil {
		t.Fatal(err)
	}
	for _, msg := range m.calls[0].Messages {
		if strings.Contains(msg.Content, "SECRET-A") {
			t.Fatalf("账号 B 收到了账号 A 的历史: %q", msg.Content)
		}
	}
	if sess.owner != 2 {
		t.Fatalf("保存后 owner = %d, want 2", sess.owner)
	}
}

func TestSessionValidOwner(t *testing.T) {
	sess := &fakeSessions{owner: 5}
	svc := newSvc(Model{}, nil, nil, nil, nil, sess)
	if !svc.SessionValid(context.Background(), 5, "id") {
		t.Fatal("同账号应有效")
	}
	if svc.SessionValid(context.Background(), 6, "id") {
		t.Fatal("换号应失效")
	}
	if !svc.SessionValid(context.Background(), 0, "id") {
		t.Fatal("游客不校验")
	}
	legacy := &fakeSessions{owner: 0, turns: []Turn{{Role: "user", Content: "legacy"}}}
	svc2 := newSvc(Model{}, nil, nil, nil, nil, legacy)
	if svc2.SessionValid(context.Background(), 5, "id") {
		t.Fatal("owner=0 的旧会话不应继续给登录账号用")
	}
}

func TestLegacyOwnerZeroHistoryDropped(t *testing.T) {
	sess := &fakeSessions{owner: 0, turns: []Turn{{Role: "user", Content: "LEGACY-SECRET"}}}
	m := &fakeModel{text: intentJSON}
	svc := newSvc(Model{Client: m}, &fakeQuota{available: true, allow: true}, fakeSettings{}, &fakeSearcher{}, &fakeUsage{}, sess)
	if _, err := collect(t, svc, ChatInput{AccountID: 7, IP: "8.8.8.8", Message: "找繁花", SessionID: "legacy-id"}); err != nil {
		t.Fatal(err)
	}
	for _, msg := range m.calls[0].Messages {
		if strings.Contains(msg.Content, "LEGACY-SECRET") {
			t.Fatalf("owner=0 历史不应注入: %q", msg.Content)
		}
	}
}

func TestCategoryWithoutKeywordAnswersWithCount(t *testing.T) {
	m := &fakeModel{text: `{"intent":"search","keyword":"","category":"科幻","sort":"hits","confidence":0.8}`}
	se := &fakeSearcher{cards: []Card{{VodID: 1, VodName: "三体"}}}
	svc := newSvc(Model{Client: m}, &fakeQuota{available: true, allow: true}, fakeSettings{}, se, &fakeUsage{}, &fakeSessions{})
	evs, err := collect(t, svc, ChatInput{AccountID: 7, IP: "8.8.8.9", Message: "我想看科幻电影"})
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) < 3 || !strings.Contains(evs[1].Text, "找到 1 部相关作品") {
		t.Fatalf("expected result count answer, got %+v", evs)
	}
	if got := trimCategorySuffix("喜剧片"); got != "喜剧" {
		t.Fatalf("trimCategorySuffix(喜剧片) = %q", got)
	}
	if got := trimCategorySuffix("科幻电影"); got != "科幻" {
		t.Fatalf("trimCategorySuffix(科幻电影) = %q", got)
	}
}
