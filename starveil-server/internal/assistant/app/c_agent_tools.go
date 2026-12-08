package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/assistant/agent"
	"github.com/RemotePinee/starveil-server/internal/assistant/intent"
	"github.com/RemotePinee/starveil-server/internal/assistant/websearch"
)

func buildCAgentTools(c *cAgentCollector, webSearchEnabled bool) []agent.Tool {
	tools := []agent.Tool{
		cListCategoriesTool{c: c},
		cSearchVodTool{c: c},
		cSearchSimilarTool{c: c},
	}
	if webSearchEnabled && c.webSearch != nil {
		tools = append(tools, cWebSearchTool{c: c})
	}
	tools = append(tools, cRecommendCardsTool{c: c})
	return tools
}

type cWebSearchTool struct{ c *cAgentCollector }

func (t cWebSearchTool) Name() string { return "web_search" }
func (t cWebSearchTool) Schema() map[string]any {
	return fnSchema(
		"web_search",
		"联网检索外部影视信息（如豆瓣高分片单、新片口碑、模糊剧情线索对应的片名）。拿到片名后必须再调 search_vod 或 recommend_cards 与站内片库核对是否收录。",
		map[string]any{
			"query": map[string]any{"type": "string", "description": "简洁精准的搜索词，如 豆瓣8.5以上 治愈电影"},
			"limit": map[string]any{"type": "integer", "description": "返回条数，1-6，默认 5"},
		},
		[]string{"query"},
	)
}
func (t cWebSearchTool) Invoke(ctx context.Context, raw string) (string, error) {
	if t.c.webSearch == nil {
		return "联网搜索当前未启用，请直接用 search_vod 检索站内片库。", nil
	}
	args := agent.DecodeArgs(raw)
	query := strArg(args, "query")
	if query == "" {
		return "", &agent.ToolError{Msg: "query 不能为空"}
	}
	limit := intArg(args, "limit")
	if limit <= 0 || limit > 6 {
		limit = 5
	}
	results, err := t.c.webSearch.Search(ctx, query, limit)
	if err != nil {
		return "联网搜索暂时不可用，请退回使用 search_vod 检索站内片库。", nil
	}
	if len(results) == 0 {
		return "未搜到相关网页结果，可换个更简短的关键词或直接查站内片库。", nil
	}
	return formatWebResultsForModel(results), nil
}

func formatWebResultsForModel(results []websearch.Result) string {
	var b strings.Builder
	for i, r := range results {
		fmt.Fprintf(&b, "%d. %s\n", i+1, r.Title)
		if r.Snippet != "" {
			fmt.Fprintf(&b, "   摘要：%s\n", r.Snippet)
		}
	}
	b.WriteString("请从上述结果提炼真实片名，并立刻通过 search_vod / recommend_cards 核对站内是否已收录。")
	return strings.TrimSpace(b.String())
}

type cListCategoriesTool struct{ c *cAgentCollector }

func (t cListCategoriesTool) Name() string { return "list_categories" }
func (t cListCategoriesTool) Schema() map[string]any {
	return fnSchema("list_categories", "列出站点全部影视分类并标明是否属于短剧分类。", map[string]any{}, nil)
}
func (t cListCategoriesTool) Invoke(ctx context.Context, _ string) (string, error) {
	cats, err := t.c.searcher.CategoriesSummary(ctx)
	if err != nil || len(cats) == 0 {
		return "暂时无法读取分类列表。", nil
	}
	var b strings.Builder
	for _, cat := range cats {
		kind := "长视频"
		if cat.IsShortPlay {
			kind = "短剧/仅App"
		}
		if cat.ParentName != "" {
			fmt.Fprintf(&b, "- %s/%s [%s]\n", cat.ParentName, cat.Name, kind)
		} else {
			fmt.Fprintf(&b, "- %s [%s]\n", cat.Name, kind)
		}
	}
	return truncRunes(b.String(), 1200), nil
}

type cSearchVodTool struct{ c *cAgentCollector }

func (t cSearchVodTool) Name() string { return "search_vod" }
func (t cSearchVodTool) Schema() map[string]any {
	return fnSchema("search_vod", "按片名关键词、演员、导演、分类、地区、年份、语言或排序检索站内片库。", map[string]any{
		"keyword":      map[string]any{"type": "string", "description": "片名或核心题材词；若按演员/导演找片请留空"},
		"actor":        map[string]any{"type": "string", "description": "演员姓名，如 成龙/周星驰"},
		"director":     map[string]any{"type": "string", "description": "导演姓名，如 张艺谋/诺兰"},
		"category":     map[string]any{"type": "string", "description": "分类名，如 电影/悬疑/喜剧/国产动漫/短剧"},
		"area":         map[string]any{"type": "string", "description": "地区，如 中国大陆/美国/日本/韩国"},
		"year":         map[string]any{"type": "string", "description": "年份，如 2024"},
		"language":     map[string]any{"type": "string", "description": "语言，如 粤语/国语"},
		"sort":         map[string]any{"type": "string", "description": "latest | hits | score"},
		"content_kind": map[string]any{"type": "string", "description": "all | long | shortplay"},
	}, nil)
}
func (t cSearchVodTool) Invoke(ctx context.Context, raw string) (string, error) {
	args := agent.DecodeArgs(raw)
	in := intent.Intent{
		Intent:   "search",
		Keyword:  strArg(args, "keyword"),
		Actor:    strArg(args, "actor"),
		Director: strArg(args, "director"),
		Category: strArg(args, "category"),
		Area:     strArg(args, "area"),
		Year:     strArg(args, "year"),
		Language: strArg(args, "language"),
		Sort:     strArg(args, "sort"),
	}
	kind := strArg(args, "content_kind")
	if kind == "" {
		kind = "all"
	}
	cards, err := t.c.searcher.SearchCatalog(ctx, in, kind, 8)
	if err != nil {
		return "检索片库出错，请换个条件重试。", nil
	}
	if len(cards) == 0 {
		if in.Actor != "" || in.Director != "" {
			return "站内片库未收录该演员或导演的匹配作品。若上下文允许未收录推荐，请通过 recommend_cards.unlisted 推荐其真实代表作，切勿用同字无关片名凑数。", nil
		}
		return "站内片库未命中匹配影片。可尝试换简短关键词、去掉年份限制，或通过 recommend_cards.unlisted 补充站外高匹配影片。", nil
	}
	t.c.remember(cards)
	return formatCardsForModel(cards), nil
}

type cSearchSimilarTool struct{ c *cAgentCollector }

func (t cSearchSimilarTool) Name() string { return "search_similar" }
func (t cSearchSimilarTool) Schema() map[string]any {
	return fnSchema("search_similar", "基于库内某部基准片（vod_id）推荐同风格、同地区或同主创的站内影片。", map[string]any{
		"vod_id": map[string]any{"type": "integer", "description": "基准影片的 vod_id"},
	}, []string{"vod_id"})
}
func (t cSearchSimilarTool) Invoke(ctx context.Context, raw string) (string, error) {
	args := agent.DecodeArgs(raw)
	vodID := intArg(args, "vod_id")
	if vodID <= 0 {
		return "", &agent.ToolError{Msg: "vod_id 必须是大于 0 的整数"}
	}
	cards, err := t.c.searcher.FindSimilar(ctx, vodID, 6)
	if err != nil || len(cards) == 0 {
		return "未找到足够相近的站内片单，可改用 search_vod 按题材或地区搜索。", nil
	}
	t.c.remember(cards)
	return formatCardsForModel(cards), nil
}

type cRecommendCardsTool struct{ c *cAgentCollector }

func (t cRecommendCardsTool) Name() string { return "recommend_cards" }
func (t cRecommendCardsTool) Schema() map[string]any {
	return fnSchema("recommend_cards", "提交本轮最终展示给用户的片单卡片（含站内命中的 vod_id 与片库未收录的影视推荐）。", map[string]any{
		"items": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"vod_id": map[string]any{"type": "integer", "description": "站内影片 ID"},
					"reason": map[string]any{"type": "string", "description": "一句推荐理由，≤35字"},
				},
				"required": []string{"vod_id"},
			},
		},
		"unlisted": map[string]any{
			"type": "array",
			"items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"title":     map[string]any{"type": "string", "description": "真实影视作品片名"},
					"year":      map[string]any{"type": "string"},
					"area":      map[string]any{"type": "string"},
					"type_name": map[string]any{"type": "string"},
					"reason":    map[string]any{"type": "string", "description": "推荐理由，≤40字"},
				},
				"required": []string{"title", "reason"},
			},
		},
	}, nil)
}

type recommendItemArg struct {
	VodID  int    `json:"vod_id"`
	Reason string `json:"reason"`
}

type recommendUnlistedArg struct {
	Title    string `json:"title"`
	Year     string `json:"year"`
	Area     string `json:"area"`
	TypeName string `json:"type_name"`
	Reason   string `json:"reason"`
}

func (t cRecommendCardsTool) Invoke(ctx context.Context, raw string) (string, error) {
	var in struct {
		Items    []recommendItemArg     `json:"items"`
		Unlisted []recommendUnlistedArg `json:"unlisted"`
	}
	_ = json.Unmarshal([]byte(raw), &in)

	out, seenID := t.collectCatalogCards(ctx, in.Items)
	if t.c.allowUnlisted {
		out = t.appendUnlistedCards(ctx, out, in.Unlisted, seenID)
	}
	out = sortPlayableFirst(out)

	t.c.mu.Lock()
	t.c.committed = out
	t.c.hasCommitted = true
	t.c.mu.Unlock()
	return fmt.Sprintf("已确认 %d 张推荐卡片，请用简短自然语言收尾回复用户。", len(out)), nil
}

func (t cRecommendCardsTool) collectCatalogCards(ctx context.Context, items []recommendItemArg) ([]Card, map[int]bool) {
	var out []Card
	seenID := map[int]bool{}
	var missingIDs []int
	reasons := map[int]string{}
	for _, it := range items {
		if it.VodID <= 0 || seenID[it.VodID] {
			continue
		}
		seenID[it.VodID] = true
		reasons[it.VodID] = truncRunes(it.Reason, 40)
		t.c.mu.Lock()
		cached, ok := t.c.pool[it.VodID]
		t.c.mu.Unlock()
		if ok {
			cached.Reason = reasons[it.VodID]
			out = append(out, cached)
		} else {
			missingIDs = append(missingIDs, it.VodID)
		}
	}
	if len(missingIDs) > 0 {
		if fetched, err := t.c.searcher.LookupByIDs(ctx, missingIDs); err == nil {
			for _, card := range fetched {
				card.Reason = reasons[card.VodID]
				out = append(out, card)
			}
		}
	}
	return out, seenID
}

func (t cRecommendCardsTool) appendUnlistedCards(
	ctx context.Context, out []Card, unlisted []recommendUnlistedArg, seenID map[int]bool,
) []Card {
	for _, u := range unlisted {
		title := strings.TrimSpace(u.Title)
		if title == "" {
			continue
		}
		// 再次按片名反查站内：只有片名精确一致且年份不冲突才升级为站内卡片（防同名不同年代作品误替换）
		if hit, ok := t.c.searcher.LookupExact(ctx, title); ok && !seenID[hit.VodID] && sameApproxYear(u.Year, hit.VodYear) {
			seenID[hit.VodID] = true
			hit.Reason = truncRunes(u.Reason, 40)
			out = append(out, hit)
			continue
		}
		out = append(out, Card{
			VodID:        0,
			VodName:      title,
			VodYear:      strings.TrimSpace(u.Year),
			VodArea:      strings.TrimSpace(u.Area),
			TypeName:     strings.TrimSpace(u.TypeName),
			Availability: AvailabilityUnlisted,
			Reason:       truncRunes(u.Reason, 45),
		})
	}
	return out
}

func fnSchema(name, desc string, props map[string]any, required []string) map[string]any {
	if required == nil {
		required = []string{}
	}
	return map[string]any{
		"type": "function",
		"function": map[string]any{
			"name":        name,
			"description": desc,
			"parameters": map[string]any{
				"type":       "object",
				"properties": props,
				"required":   required,
			},
		},
	}
}

func strArg(args map[string]any, key string) string {
	v, _ := args[key].(string)
	return strings.TrimSpace(v)
}

func intArg(args map[string]any, key string) int {
	switch v := args[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	default:
		return 0
	}
}

func formatCardsForModel(cards []Card) string {
	var b strings.Builder
	for _, c := range cards {
		tag := "长视频"
		if c.IsShortPlay {
			tag = "短剧/仅App"
		}
		fmt.Fprintf(&b, "- vod_id=%d | %s (%s/%s/%s) [%s] 评分=%s 简介=%s\n",
			c.VodID, c.VodName, c.VodYear, c.VodArea, c.TypeName, tag, c.VodScore, truncRunes(c.VodBlurb, 45))
	}
	return strings.TrimSpace(b.String())
}

func sortPlayableFirst(cards []Card) []Card {
	playable := make([]Card, 0, len(cards))
	unlisted := make([]Card, 0, len(cards))
	for _, c := range cards {
		if c.Availability == AvailabilityUnlisted {
			unlisted = append(unlisted, c)
		} else {
			playable = append(playable, c)
		}
	}
	return append(playable, unlisted...)
}

func sameApproxYear(want, got string) bool {
	w := strings.TrimSpace(want)
	g := strings.TrimSpace(got)
	if w == "" || g == "" {
		return true
	}
	return w == g
}
