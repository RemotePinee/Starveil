package app

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/RemotePinee/starveil-server/internal/assistant/agent"
	"github.com/RemotePinee/starveil-server/internal/assistant/llm"
	"github.com/RemotePinee/starveil-server/internal/assistant/websearch"
)

const cAgentPrompt = `你是 Starveil 影视站的 AI 选片顾问，负责帮用户从片库找片，并在片库未收录时提供真实的影库推荐。
工作流程：
1. 立即调用工具查库：需要精准分类时可先调 list_categories；按片名/类型/地区/年份找片调 search_vod；找某位演员或导演的作品时（如"成龙的电影"、"张艺谋导演"），务必把人名填进 search_vod 的 actor 或 director 参数，不要塞进 keyword（避免《鲤跃成龙》这类片名含同字的无关剧误命中）；找"类似某部片"时先找基准片 vod_id 再调 search_similar。
2. 端能力规则：如果当前是 web 端（见上下文说明），标记为 [短剧/仅App] 的影片无法在网页端直接播放；除非用户明确要看短剧，否则优先用 content_kind="long" 查长视频。
3. 选片定稿：找到结果后，**必须调用 recommend_cards** 提交最终卡片（传入站内命中的 vod_id 及每部 ≤35 字的推荐理由）。
4. 未收录片目（重要）：如果库内确实查不到用户想看的真实作品（或某演员/导演的代表作），且上下文允许推荐未收录影片，**必须调用 recommend_cards 的 unlisted 参数**给出 2-5 部真实存在的经典影视作品（片名、年份、类型、推荐理由），绝不编造不存在的片名，也绝不要只回复"我来查一下"或"没找到"就结束。
5. 回复正文要求：调用工具期间**不要输出“我来查一下”等过渡废话**；仅在工具定稿后用自然、干练的中文直接给出 1-3 句导语或观影建议（可高亮《片名》），不要输出 JSON 或 Markdown 代码块，不要暴露表名或内部字段。`

type cAgentCollector struct {
	mu            sync.Mutex
	searcher      CatalogAgentSearcher
	webSearch     websearch.Searcher
	platform      string
	allowUnlisted bool
	webFilter     bool
	maxCards      int
	pool          map[int]Card
	searchOrder   []int
	committed     []Card
	hasCommitted  bool
}

func (c *cAgentCollector) remember(cards []Card) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, card := range cards {
		if card.VodID <= 0 {
			continue
		}
		if _, ok := c.pool[card.VodID]; !ok {
			c.searchOrder = append(c.searchOrder, card.VodID)
		}
		c.pool[card.VodID] = card
	}
}

func (c *cAgentCollector) result() []Card {
	c.mu.Lock()
	defer c.mu.Unlock()
	var out []Card
	if c.hasCommitted {
		out = append([]Card(nil), c.committed...)
	} else {
		for _, id := range c.searchOrder {
			if card, ok := c.pool[id]; ok {
				out = append(out, card)
			}
			if len(out) >= c.maxCards {
				break
			}
		}
	}
	return normalizeCardsForPlatform(out, c.platform, c.webFilter, c.maxCards)
}

// SetWebSearch 挂载联网搜索解析器；未开启或未配置时静默退回纯站内工具。
func (s *Service) SetWebSearch(ws websearch.Searcher) *Service {
	s.WebSearch = ws
	return s
}

func (s *Service) runCAgent(
	ctx context.Context, in ChatInput, tier string, history []Turn, streamer llm.Streamer, emit func(Event),
) (string, []Card, bool) {
	collector, ok := s.newCAgentCollector(in)
	if !ok {
		return "", nil, false
	}
	webEnabled := collector.webSearch != nil && collector.webSearch.Available(ctx)
	ag := agent.Agent{
		Instructions: buildCAgentInstructions(collector.platform, collector.allowUnlisted, webEnabled, collector.maxCards),
		Tools:        buildCAgentTools(collector, webEnabled),
	}
	runner := newCAgentRunner(streamer, webEnabled, emit)
	emit(Event{Type: "status", Step: "understanding", Text: "正在理解你的观影需求…"})

	start := s.Now()
	mctx, cancel := context.WithTimeout(ctx, agentBudget)
	defer cancel()

	var streamed strings.Builder
	hist := historyMessages(history)
	out, err := runner.RunWithHistory(mctx, ag, hist, in.Message, func(delta string) {
		streamed.WriteString(delta)
		emit(Event{Type: "delta", Text: delta})
	})
	if err == nil && out.ToolCalls == 0 && len(collector.result()) == 0 {
		out = nudgeCAgent(mctx, runner, ag, hist, in.Message, out, &streamed, emit)
	}
	return s.finishCAgent(ctx, in, tier, start, out, err, collector.result(), &streamed, emit)
}

func (s *Service) newCAgentCollector(in ChatInput) (*cAgentCollector, bool) {
	cs, ok := s.Searcher.(CatalogAgentSearcher)
	if !ok {
		return nil, false
	}
	return &cAgentCollector{
		searcher:      cs,
		webSearch:     s.WebSearch,
		platform:      normalizePlatform(in.Platform),
		allowUnlisted: s.settingInt("assistant.allow_unlisted", 1, 0, 1) == 1,
		webFilter:     s.settingInt("assistant.web_shortplay_filter", 0, 0, 1) == 1,
		maxCards:      s.settingInt("assistant.max_cards", 6, 1, 12),
		pool:          map[int]Card{},
	}, true
}

func newCAgentRunner(streamer llm.Streamer, webEnabled bool, emit func(Event)) *agent.Runner {
	turns := 4
	if webEnabled {
		turns = 5
	}
	return &agent.Runner{
		Model:       streamer,
		MaxTurns:    turns,
		Temperature: 0.3,
		MaxTokens:   600,
		OnToolCall: func(name, _ string) {
			if label := toolStatusLabel(name); label != "" {
				emit(Event{Type: "status", Step: name, Text: label})
			}
		},
	}
}

// nudgeCAgent 防止部分模型只说了一句“我来查一下”就结束而未调工具：追加一次强制执行轮。
func nudgeCAgent(
	ctx context.Context, runner *agent.Runner, ag agent.Agent, hist []llm.Message,
	userMsg string, out agent.Result, streamed *strings.Builder, emit func(Event),
) agent.Result {
	if strings.TrimSpace(out.Text) != "" {
		hist = append(hist,
			llm.Message{Role: "user", Content: userMsg},
			llm.Message{Role: "assistant", Content: out.Text},
		)
		emit(Event{Type: "delta", Text: "\n\n"})
	}
	nudge := "请立刻调用 search_vod 检索站内片库；若未收录则调用 recommend_cards 的 unlisted 推荐真实影视作品，不要仅回复过渡语句。"
	if out2, err2 := runner.RunWithHistory(ctx, ag, hist, nudge, func(delta string) {
		streamed.WriteString(delta)
		emit(Event{Type: "delta", Text: delta})
	}); err2 == nil {
		out.InputTokens += out2.InputTokens
		out.OutputTokens += out2.OutputTokens
		out.Text = out2.Text
		out.ToolCalls += out2.ToolCalls
	}
	return out
}

func (s *Service) finishCAgent(
	ctx context.Context, in ChatInput, tier string, start time.Time,
	out agent.Result, err error, cards []Card, streamed *strings.Builder, emit func(Event),
) (string, []Card, bool) {
	if err != nil {
		if len(cards) > 0 {
			if streamed.Len() == 0 {
				emit(Event{Type: "delta", Text: fmt.Sprintf("为你找到 %d 部相关作品：", len(cards))})
			}
			return strings.TrimSpace(streamed.String()), cards, true
		}
		if streamed.Len() > 0 {
			emit(Event{Type: "error", Code: "timeout", Message: "检索耗时较长，请重试或换个问法"})
			return strings.TrimSpace(streamed.String()), nil, true
		}
		return "", nil, false
	}

	s.recordUsage(ctx, UsageRecord{
		Caller: "c_end", CallType: "agent", Tier: tier,
		SessionID: sessionDigest(in.SessionID), RequestID: in.RequestID,
		Provider: s.Model.Provider, Model: s.Model.Model,
		InputTokens: out.InputTokens, OutputTokens: out.OutputTokens,
		LatencyMS: int(s.Now().Sub(start).Milliseconds()),
		TTFBMS:    0, FinishReason: string(llm.FinishStop), At: s.Now(),
	})

	finalText := strings.TrimSpace(out.Text)
	if finalText == "" && streamed.Len() == 0 {
		if len(cards) > 0 {
			finalText = fmt.Sprintf("为你精选了 %d 部相关影片：", len(cards))
		} else {
			finalText = "片库暂未收录高度匹配的作品，可以换个关键词、演员或年份试试。"
		}
		emit(Event{Type: "delta", Text: finalText})
	}
	return finalText, cards, true
}

func buildCAgentInstructions(platform string, allowUnlisted, webEnabled bool, maxCards int) string {
	var b strings.Builder
	b.WriteString(cAgentPrompt)
	fmt.Fprintf(&b, "\n\n当前客户端：%s；单轮最多推荐 %d 部。", platformLabel(platform), maxCards)
	if platform == "web" {
		b.WriteString("（web 端无法播放短剧，普通找片请传 content_kind=\"long\"）")
	} else {
		b.WriteString("（原生端短剧可正常播放，命中短剧照常给播放入口）")
	}
	if webEnabled {
		b.WriteString("\n联网搜索：已启用。遇到豆瓣高分榜、实时新片口碑或模糊剧情线索时，先调 web_search 查真实片名，再调 search_vod / recommend_cards 与站内片库对比，并在回复中清晰说明哪些「站内已收录可直接看」、哪些「暂未收录可求片」。")
	}
	if allowUnlisted {
		b.WriteString("\n片库未收录模式：已开启（查不到时可通过 recommend_cards.unlisted 补充真实影片推荐）。")
	} else {
		b.WriteString("\n片库未收录模式：已关闭（只推荐站内查到的影片）。")
	}
	return b.String()
}

// platformLabel 给模型看的端名。内部值保持 web/android/ios 三态，别把 iOS 说成 web。
func platformLabel(platform string) string {
	switch platform {
	case "android":
		return "Android App"
	case "ios":
		return "iOS App"
	default:
		return "web"
	}
}

func toolStatusLabel(name string) string {
	switch name {
	case "list_categories":
		return "正在核对站点分类…"
	case "web_search":
		return "正在联网检索口碑与片单…"
	case "search_vod":
		return "正在检索站内片库并对比收录…"
	case "search_similar":
		return "正在匹配同风格佳作…"
	case "recommend_cards":
		return "正在整理已收录与未收录片单…"
	default:
		return ""
	}
}
