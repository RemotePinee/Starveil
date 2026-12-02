package app

import (
	"context"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/assistant/intent"
	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// MySQLSettings 从 setting 表读数值配置。
type MySQLSettings struct{ Repo *mysql.AdminHomeRepo }

// SettingInt 读一个整数配置；缺行/非法/为空返回 def。
func (s MySQLSettings) SettingInt(ctx context.Context, key string, def int) (int, error) {
	pairs, err := s.Repo.ListSettings(ctx)
	if err != nil {
		return def, err
	}
	for _, p := range pairs {
		if p.Key != key {
			continue
		}
		v, perr := strconv.Atoi(strings.TrimSpace(p.Value))
		if perr != nil || v < 0 {
			return def, nil
		}
		return v, nil
	}
	return def, nil
}

// MySQLSearch 用现有片库查询拼卡片，并结合后台 shortplay_type_id 标注短剧归属。
type MySQLSearch struct {
	Vod      *mysql.VodRepo
	Settings *mysql.AdminHomeRepo
}

// Search 按意图查库（兼容旧调用方）；detail 直接按 vod_id 取详情。
func (s MySQLSearch) Search(ctx context.Context, in intent.Intent, limit int) ([]Card, error) {
	return s.SearchCatalog(ctx, in, "all", limit)
}

// SearchCatalog 支持 contentKind（all | long | shortplay）过滤，并标注每张卡的 IsShortPlay。
func (s MySQLSearch) SearchCatalog(ctx context.Context, in intent.Intent, contentKind string, limit int) ([]Card, error) {
	shortSet := s.shortplayIDSet(ctx)
	if in.Intent == "detail" && in.VodID > 0 {
		d, err := s.Vod.Detail(ctx, in.VodID, 0)
		if err != nil {
			return nil, nil
		}
		return []Card{cardOf(d.Item, d, shortSet)}, nil
	}
	if !hasCatalogCriteria(in) {
		return nil, nil
	}
	filter := s.buildCatalogFilter(ctx, in, contentKind, limit)
	if in.Actor != "" || in.Director != "" {
		return s.searchCatalogByCredit(ctx, filter, in, shortSet, contentKind, limit)
	}
	items, _, err := s.Vod.List(ctx, filter)
	if err != nil {
		return nil, err
	}
	out := s.hydrateAndFilter(ctx, items, shortSet, contentKind, limit)
	out = s.mergeKeywordCreditCards(ctx, filter, in.Keyword, shortSet, contentKind, limit, out)
	if len(out) == 0 {
		if term := fallbackSearchTerm(in); term != "" {
			if fb, ferr := s.Vod.SearchByText(ctx, filter, term); ferr == nil {
				out = s.hydrateAndFilter(ctx, fb, shortSet, contentKind, limit)
			}
		}
	}
	return out, nil
}

func hasCatalogCriteria(in intent.Intent) bool {
	return strings.TrimSpace(in.Keyword) != "" || in.Actor != "" || in.Director != "" ||
		in.Category != "" || in.Area != "" || in.Year != "" || in.Language != ""
}

func (s MySQLSearch) buildCatalogFilter(ctx context.Context, in intent.Intent, contentKind string, limit int) vod.Filter {
	fetchLimit := limit
	if contentKind == "long" || contentKind == "shortplay" {
		fetchLimit = limit * 2
	}
	filter := vod.Filter{
		Keyword: in.Keyword, Area: in.Area, Year: in.Year, Lang: in.Language,
		Order: orderFromIntent(in.Sort), Page: 1, Limit: fetchLimit,
	}
	if in.Category == "" {
		return filter
	}
	if ids := s.matchCategoryIDs(ctx, in.Category); len(ids) > 0 {
		filter.TypeIDs = ids
	} else if filter.Keyword == "" && in.Actor == "" && in.Director == "" {
		filter.Keyword = in.Category
	}
	return filter
}

func (s MySQLSearch) searchCatalogByCredit(
	ctx context.Context, filter vod.Filter, in intent.Intent, shortSet map[int]bool, contentKind string, limit int,
) ([]Card, error) {
	items, err := s.Vod.SearchByCredit(ctx, filter, in.Actor, in.Director)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 && len(filter.TypeIDs) > 0 {
		filter.TypeIDs = nil
		items, _ = s.Vod.SearchByCredit(ctx, filter, in.Actor, in.Director)
	}
	return s.hydrateAndFilter(ctx, items, shortSet, contentKind, limit), nil
}

func (s MySQLSearch) mergeKeywordCreditCards(
	ctx context.Context, filter vod.Filter, keyword string, shortSet map[int]bool, contentKind string, limit int, out []Card,
) []Card {
	kw := strings.TrimSpace(keyword)
	if kw == "" || len(out) >= limit {
		return out
	}
	byCredit, err := s.Vod.SearchByCredit(ctx, filter, kw, kw)
	if err != nil || len(byCredit) == 0 {
		return out
	}
	seen := make(map[int]bool, len(out))
	for _, c := range out {
		seen[c.VodID] = true
	}
	for _, c := range s.hydrateAndFilter(ctx, byCredit, shortSet, contentKind, limit) {
		if !seen[c.VodID] && len(out) < limit {
			out = append(out, c)
			seen[c.VodID] = true
		}
	}
	return out
}

// CategoriesSummary 返回带短剧标识的站点分类清单，供 Agent 工具精确选类。
func (s MySQLSearch) CategoriesSummary(ctx context.Context) ([]CategorySummary, error) {
	cats, err := s.Vod.Categories(ctx)
	if err != nil {
		return nil, err
	}
	shortSet := s.shortplayIDSet(ctx)
	byID := make(map[int]string, len(cats))
	for _, c := range cats {
		byID[c.ID] = c.Name
	}
	out := make([]CategorySummary, 0, len(cats))
	for _, c := range cats {
		out = append(out, CategorySummary{
			ID:          c.ID,
			Name:        c.Name,
			ParentName:  byID[c.ParentID],
			IsShortPlay: shortSet[c.ID] || shortSet[c.ParentID],
		})
	}
	return out, nil
}

// FindSimilar 基于 VodRepo.Detail 内的 smartRelated 算法做多维相似推荐。
func (s MySQLSearch) FindSimilar(ctx context.Context, vodID, limit int) ([]Card, error) {
	if vodID <= 0 {
		return nil, nil
	}
	detail, err := s.Vod.Detail(ctx, vodID, limit)
	if err != nil {
		return nil, nil
	}
	shortSet := s.shortplayIDSet(ctx)
	return s.hydrateAndFilter(ctx, detail.Related, shortSet, "all", limit), nil
}

// LookupByIDs 批量读取完整卡片详情。
func (s MySQLSearch) LookupByIDs(ctx context.Context, ids []int) ([]Card, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	items, err := s.Vod.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	return s.hydrateAndFilter(ctx, items, s.shortplayIDSet(ctx), "all", len(ids)), nil
}

// LookupExact 仅按精确片名反查库内是否已收录（严禁子串模糊命中，避免“奇迹”误撞“奇迹少女第六季”）。
func (s MySQLSearch) LookupExact(ctx context.Context, title string) (Card, bool) {
	clean := strings.TrimSpace(strings.Trim(title, "《》"))
	if clean == "" {
		return Card{}, false
	}
	items, _, err := s.Vod.List(ctx, vod.Filter{Keyword: clean, Page: 1, Limit: 10})
	if err != nil || len(items) == 0 {
		return Card{}, false
	}
	shortSet := s.shortplayIDSet(ctx)
	for _, it := range items {
		if strings.EqualFold(strings.TrimSpace(it.Name), clean) {
			hydrated := s.hydrateAndFilter(ctx, []vod.Item{it}, shortSet, "all", 1)
			if len(hydrated) > 0 {
				return hydrated[0], true
			}
		}
	}
	return Card{}, false
}

func (s MySQLSearch) hydrateAndFilter(
	ctx context.Context, items []vod.Item, shortSet map[int]bool, contentKind string, limit int,
) []Card {
	out := make([]Card, 0, len(items))
	for _, it := range items {
		isShort := shortSet[it.CategoryID]
		if contentKind == "long" && isShort {
			continue
		}
		if contentKind == "shortplay" && !isShort {
			continue
		}
		c := cardOf(it, vod.Detail{}, shortSet)
		if d, derr := s.Vod.Detail(ctx, it.ID, 0); derr == nil {
			c = cardOf(it, d, shortSet)
		}
		out = append(out, c)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

func (s MySQLSearch) shortplayIDSet(ctx context.Context) map[int]bool {
	out := map[int]bool{}
	if s.Settings == nil {
		return out
	}
	pairs, err := s.Settings.ListSettings(ctx)
	if err != nil {
		return out
	}
	cats, _ := s.Vod.Categories(ctx)
	var seeds []int
	for _, p := range pairs {
		switch p.Key {
		case "shortplay_type_id", "shortplay_tab_type_ids", "shortplay_search_type_id":
			for _, part := range strings.Split(p.Value, ",") {
				if id, cerr := strconv.Atoi(strings.TrimSpace(part)); cerr == nil && id > 0 {
					seeds = append(seeds, id)
				}
			}
		}
	}
	for _, seed := range seeds {
		out[seed] = true
		for _, id := range vod.ExpandCategories(cats, seed) {
			out[id] = true
		}
	}
	return out
}

func orderFromIntent(sort string) vod.Order {
	switch sort {
	case "latest":
		return vod.OrderNewest
	case "hits":
		return vod.OrderHits
	case "score":
		return vod.OrderScore
	default:
		return ""
	}
}

func (s MySQLSearch) matchCategoryIDs(ctx context.Context, raw string) []int {
	cats, err := s.Vod.Categories(ctx)
	if err != nil || len(cats) == 0 {
		return nil
	}
	target := strings.TrimSpace(raw)
	trimmed := trimCategorySuffix(target)
	var exact, loose, substr []int
	for _, c := range cats {
		name := strings.TrimSpace(c.Name)
		switch {
		case strings.EqualFold(name, target):
			exact = append(exact, c.ID)
		case trimmed != "" && strings.EqualFold(name, trimmed):
			loose = append(loose, c.ID)
		case trimmed != "" && strings.Contains(name, trimmed):
			substr = append(substr, c.ID)
		case strings.Contains(name, target):
			substr = append(substr, c.ID)
		}
	}
	if len(exact) > 0 {
		return append(exact, substr...)
	}
	if len(loose) > 0 {
		return append(loose, substr...)
	}
	return substr
}

func fallbackSearchTerm(in intent.Intent) string {
	if kw := strings.TrimSpace(in.Keyword); kw != "" {
		return kw
	}
	cat := strings.TrimSpace(in.Category)
	if cat == "" {
		return ""
	}
	if trimmed := trimCategorySuffix(cat); trimmed != "" {
		return trimmed
	}
	return cat
}

func trimCategorySuffix(s string) string {
	for _, suf := range []string{"电影", "动漫", "剧集", "片", "剧"} {
		if strings.HasSuffix(s, suf) && len(s) > len(suf) {
			return strings.TrimSpace(strings.TrimSuffix(s, suf))
		}
	}
	return ""
}

func cardOf(it vod.Item, d vod.Detail, shortSet map[int]bool) Card {
	isShort := shortSet[it.CategoryID]
	c := Card{
		VodID: it.ID, VodName: it.Name, VodPic: it.Poster, VodPicSlide: it.Backdrop,
		VodYear: it.Year, VodArea: it.Area, TypeName: it.Category,
		VodBlurb: truncRunes(it.Blurb, 80), VodScore: it.Score,
		VodRemarks: strings.TrimSpace(it.Remarks), IsShortPlay: isShort,
	}
	for _, src := range d.Sources {
		if len(src.Episodes) > 0 {
			c.URLCount++
			if !c.HasPlay {
				c.HasPlay = true
				c.PlaySID = src.Index
				c.PlayEpisode = src.Episodes[0].Number
			}
		}
	}
	return c
}

func truncRunes(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= n {
		return string(r)
	}
	return string(r[:n])
}

// MySQLUsage 写模型成本表。
type MySQLUsage struct{ Repo *mysql.AssistantRepo }

// RecordUsage 落一行 assistant_usage；失败只丢成本数据，不影响回答。
func (u MySQLUsage) RecordUsage(ctx context.Context, r UsageRecord) error {
	return u.Repo.InsertUsage(ctx, mysql.AssistantUsage{
		Caller: r.Caller, AdminID: r.AdminID, SessionID: r.SessionID, RequestID: r.RequestID,
		CallType: r.CallType, Tier: r.Tier,
		Provider: r.Provider, Model: r.Model,
		InputTokens: r.InputTokens, OutputTokens: r.OutputTokens,
		LatencyMS: r.LatencyMS, TTFBMS: r.TTFBMS, FinishReason: r.FinishReason, At: r.At,
	})
}
