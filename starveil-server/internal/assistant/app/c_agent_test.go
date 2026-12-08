package app

import (
	"context"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/assistant/intent"
	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
	"github.com/RemotePinee/starveil-server/internal/assistant/websearch"
)

type fakeAgentStreamer struct {
	results []llm.Result
	calls   []llm.ChatRequest
}

func (f *fakeAgentStreamer) Chat(_ context.Context, req llm.ChatRequest) (llm.Result, error) {
	return f.ChatStream(context.Background(), req, nil)
}

func (f *fakeAgentStreamer) ChatStream(_ context.Context, req llm.ChatRequest, onDelta func(string)) (llm.Result, error) {
	f.calls = append(f.calls, req)
	res := f.results[len(f.calls)-1]
	if onDelta != nil && res.Text != "" {
		onDelta(res.Text)
	}
	return res, nil
}

type fakeCatalogSearcher struct {
	categories []CategorySummary
	byKeyword  map[string][]Card
	byActor    map[string][]Card
	similar    map[int][]Card
	exact      map[string]Card
}

func (f *fakeCatalogSearcher) Search(ctx context.Context, in intent.Intent, limit int) ([]Card, error) {
	return f.SearchCatalog(ctx, in, "all", limit)
}

func (f *fakeCatalogSearcher) CategoriesSummary(context.Context) ([]CategorySummary, error) {
	return f.categories, nil
}

func (f *fakeCatalogSearcher) SearchCatalog(_ context.Context, in intent.Intent, contentKind string, limit int) ([]Card, error) {
	list := f.byKeyword[in.Keyword]
	if in.Actor != "" {
		list = f.byActor[in.Actor]
	}
	var out []Card
	for _, c := range list {
		if contentKind == "long" && c.IsShortPlay {
			continue
		}
		if contentKind == "shortplay" && !c.IsShortPlay {
			continue
		}
		out = append(out, c)
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (f *fakeCatalogSearcher) FindSimilar(_ context.Context, vodID, limit int) ([]Card, error) {
	list := f.similar[vodID]
	if len(list) > limit {
		return list[:limit], nil
	}
	return list, nil
}

func (f *fakeCatalogSearcher) LookupByIDs(context.Context, []int) ([]Card, error) { return nil, nil }

func (f *fakeCatalogSearcher) LookupExact(_ context.Context, title string) (Card, bool) {
	c, ok := f.exact[title]
	return c, ok
}

type fakeOpsData struct {
	settings string
	vod      string
	collect  string
	insights string
}

func (f fakeOpsData) SettingsSnapshot(context.Context, string) string { return f.settings }
func (f fakeOpsData) VodInspect(context.Context, string) string       { return f.vod }
func (f fakeOpsData) CollectInspect(context.Context) string           { return f.collect }
func (f fakeOpsData) AssistantInsights(context.Context) string        { return f.insights }

func TestCAgentWebShortplayAndUnlistedReverseLookup(t *testing.T) {
	se := &fakeCatalogSearcher{
		byKeyword: map[string][]Card{
			"悬疑": {
				{VodID: 10, VodName: "隐秘角落短剧", IsShortPlay: true, HasPlay: true, PlaySID: 0, PlayEpisode: 1},
				{VodID: 11, VodName: "漫长的季节", IsShortPlay: false, HasPlay: true, PlaySID: 0, PlayEpisode: 1},
			},
		},
		exact: map[string]Card{
			"漫长的季节": {VodID: 11, VodName: "漫长的季节", IsShortPlay: false, HasPlay: true},
		},
	}
	model := &fakeAgentStreamer{
		results: []llm.Result{
			{
				FinishReason: llm.FinishToolCalls,
				ToolCalls:    []llm.ToolCall{{ID: "t1", Name: "search_vod", Arguments: `{"keyword":"悬疑"}`}},
			},
			{
				FinishReason: llm.FinishToolCalls,
				ToolCalls: []llm.ToolCall{{
					ID:        "t2",
					Name:      "recommend_cards",
					Arguments: `{"items":[{"vod_id":10,"reason":"高能反转短剧"}],"unlisted":[{"title":"繁花","year":"2023","type_name":"剧情","reason":"时代群像口碑佳作"}]}`,
				}},
			},
			{Text: "为你挑出 1 部短剧与 1 部待收录佳作《繁花》。", Usage: llm.Usage{InputTokens: 30, OutputTokens: 20}},
		},
	}
	svc := newSvc(Model{Client: model, Provider: "openai", Model: "gpt"},
		&fakeQuota{available: true, allow: true}, fakeSettings{}, se, &fakeUsage{}, &fakeSessions{})

	evs, err := collect(t, svc, ChatInput{AccountID: 5, IP: "1.2.3.4", Platform: "web", Message: "推荐悬疑"})
	if err != nil {
		t.Fatal(err)
	}
	var gotCards []Card
	var gotStatus bool
	for _, ev := range evs {
		if ev.Type == "status" {
			gotStatus = true
		}
		if ev.Type == "cards" {
			gotCards = ev.Cards
		}
	}
	if !gotStatus {
		t.Fatal("expected status SSE events during agent tool loop")
	}
	if len(gotCards) != 2 {
		t.Fatalf("got %d cards, want 2: %+v", len(gotCards), gotCards)
	}
	if gotCards[0].Availability != AvailabilityAppOnly || gotCards[0].HasPlay {
		t.Fatalf("web shortplay must be app_only with HasPlay=false: %+v", gotCards[0])
	}
	if gotCards[1].Availability != AvailabilityUnlisted || gotCards[1].VodID != 0 || gotCards[1].VodName != "繁花" {
		t.Fatalf("unlisted card mismatch: %+v", gotCards[1])
	}
}

func TestAdminDualModeKBAndOpsSkills(t *testing.T) {
	model := &fakeAgentStreamer{
		results: []llm.Result{
			{
				FinishReason: llm.FinishToolCalls,
				ToolCalls:    []llm.ToolCall{{ID: "a1", Name: "get_assistant_insights", Arguments: "{}"}},
			},
			{Text: "近24小时调用12次，待求片《繁花》。"},
		},
	}
	svc := newSvc(Model{Client: model, Provider: "openai", Model: "gpt"}, nil, fakeSettings{}, nil, &fakeUsage{}, nil)
	svc.SetOpsData(fakeOpsData{insights: "近24小时调用 12 次，热门求片：繁花"})

	// 1. 显式切到 kb 模式：不得调用模型
	kbAns, err := svc.AdminAnswerStream(context.Background(), AdminInput{Mode: "kb", Message: "怎么配置模型"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if kbAns.Mode != "kb" || len(model.calls) != 0 {
		t.Fatalf("kb mode called model or wrong mode: mode=%s calls=%d", kbAns.Mode, len(model.calls))
	}

	// 2. agent 模式：触发运维 skill 并流式返回
	var steps []string
	var streamed strings.Builder
	agAns, err := svc.AdminAnswerStream(context.Background(), AdminInput{
		Mode:    "agent",
		Message: "最近助手调用和求片情况怎样",
	}, func(d string) { streamed.WriteString(d) }, func(s string) { steps = append(steps, s) })
	if err != nil {
		t.Fatal(err)
	}
	if agAns.Mode != "agent" || len(steps) != 1 || !strings.Contains(streamed.String(), "繁花") {
		t.Fatalf("agent mode unexpected: ans=%+v steps=%v text=%q", agAns, steps, streamed.String())
	}
}

func TestActorSearchDoesNotMatchTitleSubstringAndSingleCopy(t *testing.T) {
	se := &fakeCatalogSearcher{
		byKeyword: map[string][]Card{
			"成龙": {{VodID: 99, VodName: "鲤跃成龙", IsShortPlay: true}},
		},
		byActor: map[string][]Card{
			"成龙": {{VodID: 201, VodName: "警察故事", HasPlay: true}},
		},
	}
	model := &fakeAgentStreamer{
		results: []llm.Result{
			{
				FinishReason: llm.FinishToolCalls,
				ToolCalls:    []llm.ToolCall{{ID: "t1", Name: "search_vod", Arguments: `{"actor":"成龙","category":"电影","content_kind":"long"}`}},
			},
			{
				FinishReason: llm.FinishToolCalls,
				ToolCalls:    []llm.ToolCall{{ID: "t2", Name: "recommend_cards", Arguments: `{"items":[{"vod_id":201,"reason":"成龙经典动作片"}]}`}},
			},
			{Text: "为你找到成龙主演的经典动作电影《警察故事》。"},
		},
	}
	svc := newSvc(Model{Client: model, Provider: "openai", Model: "gpt"},
		&fakeQuota{available: true, allow: true}, fakeSettings{}, se, &fakeUsage{}, &fakeSessions{})

	evs, err := collect(t, svc, ChatInput{AccountID: 7, IP: "1.2.3.4", Platform: "web", Message: "找点成龙的电影"})
	if err != nil {
		t.Fatal(err)
	}
	var cards []Card
	for _, ev := range evs {
		if ev.Type == "cards" {
			cards = ev.Cards
		}
	}
	if len(cards) != 1 || cards[0].VodName != "警察故事" {
		t.Fatalf("expected 警察故事 without title false positive, got %+v", cards)
	}
	if kw := keywordFallback("找点成龙的电影"); kw != "成龙" {
		t.Fatalf("keywordFallback=%q want 成龙", kw)
	}
	singleMsg := answerText(intent.Intent{Keyword: "警察故事"}, 1, 1, false, "")
	if strings.Contains(singleMsg, "这几部") || strings.Contains(singleMsg, "几部") {
		t.Fatalf("single result copy must not use plural: %q", singleMsg)
	}
	if sameApproxYear("1989", "2026") {
		t.Fatal("different release years must not match")
	}
	if !sameApproxYear("1989", "1989") || !sameApproxYear("", "1989") {
		t.Fatal("matching or empty year should be allowed")
	}
}

type fakeWebSearcher struct {
	available bool
	results   []websearch.Result
	queries   []string
}

func (f *fakeWebSearcher) Available(context.Context) bool { return f.available }
func (f *fakeWebSearcher) Search(_ context.Context, query string, _ int) ([]websearch.Result, error) {
	f.queries = append(f.queries, query)
	return f.results, nil
}

func TestCAgentWebSearchToolAndPlayableFirstSorting(t *testing.T) {
	se := &fakeCatalogSearcher{
		exact: map[string]Card{
			"海街日记": {VodID: 99, VodName: "海街日记", VodYear: "2015", HasPlay: true, Availability: AvailabilityPlayable},
		},
	}
	ws := &fakeWebSearcher{
		available: true,
		results: []websearch.Result{
			{Title: "豆瓣高分治愈电影推荐", Snippet: "海街日记 8.8、小森林 9.0"},
		},
	}
	model := &fakeAgentStreamer{
		results: []llm.Result{
			{
				FinishReason: llm.FinishToolCalls,
				ToolCalls:    []llm.ToolCall{{ID: "w1", Name: "web_search", Arguments: `{"query":"豆瓣8.5以上治愈电影"}`}},
			},
			{
				FinishReason: llm.FinishToolCalls,
				ToolCalls: []llm.ToolCall{{
					ID:   "w2",
					Name: "recommend_cards",
					Arguments: `{"unlisted":[` +
						`{"title":"小森林","year":"2014","type_name":"剧情","reason":"豆瓣 9.0 治愈系经典"},` +
						`{"title":"海街日记","year":"2015","type_name":"剧情","reason":"豆瓣 8.8 温暖家庭片"}` +
						`]}`,
				}},
			},
			{Text: "站内已收录《海街日记》，《小森林》暂未收录可一键求片。"},
		},
	}
	svc := newSvc(Model{Client: model, Provider: "openai", Model: "test"},
		&fakeQuota{available: true, allow: true},
		fakeSettings{"assistant.allow_unlisted": 1, "assistant.max_cards": 6}, se, &fakeUsage{}, &fakeSessions{}).
		SetWebSearch(ws)

	evs, err := collect(t, svc, ChatInput{AccountID: 8, IP: "1.2.3.4", Platform: "ios", Message: "豆瓣8.5以上治愈电影"})
	if err != nil {
		t.Fatal(err)
	}
	if len(ws.queries) != 1 {
		t.Fatalf("expected web_search called once, got %v", ws.queries)
	}
	var cards []Card
	for _, ev := range evs {
		if ev.Type == "cards" {
			cards = ev.Cards
		}
	}
	if len(cards) != 2 {
		t.Fatalf("want 2 cards, got %+v", cards)
	}
	// 站内已收录（海街日记）必须排在未收录（小森林）之前
	if cards[0].VodName != "海街日记" || cards[0].Availability != AvailabilityPlayable {
		t.Fatalf("expected playable card first, got %+v", cards[0])
	}
	if cards[1].VodName != "小森林" || cards[1].Availability != AvailabilityUnlisted {
		t.Fatalf("expected unlisted card second, got %+v", cards[1])
	}

	// 关闭时绝不暴露 web_search 工具
	offTools := buildCAgentTools(&cAgentCollector{webSearch: &fakeWebSearcher{available: false}}, false)
	for _, tool := range offTools {
		if tool.Name() == "web_search" {
			t.Fatal("web_search tool must not be registered when disabled")
		}
	}
}
