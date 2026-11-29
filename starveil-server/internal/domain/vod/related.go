package vod

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
)

// RelatedTarget 描述详情页相关推荐的基准影片特征。
type RelatedTarget struct {
	ID           int
	CategoryID   int
	ParentID     int
	Name         string
	Class        string
	Area         string
	Year         string
	Lang         string
	Actor        string
	Director     string
	ShortPlayIDs []int
}

// RelatedCandidate 是参与相关度打分的候选影片。
type RelatedCandidate struct {
	Item
	ParentID int
	Class    string
	Lang     string
	Actor    string
	Director string
	Hits     int
	ScoreNum float64
}

// RankRelated 基于多维特征对候选片打分并过滤无效/异构条目，返回最相关的前 limit 部。
//
// 算法刻意与主列表（updated_at DESC）脱钩：同地区、同题材/语言、相近年份、同主创、
// 含有效封面图的影片会排在最前，避免欧美真人电影下方冒出一排日本动画番剧。
func RankRelated( //nolint:cyclop // 基线遗留复杂度；拆分属业务重构，另排任务，本次不动业务逻辑
	target RelatedTarget,
	candidates []RelatedCandidate,
	excludeCatIDs []int,
	limit int,
) []Item {
	if limit <= 0 || len(candidates) == 0 {
		return nil
	}
	excludeCats := makeIDSet(excludeCatIDs)
	shortPlays := makeIDSet(target.ShortPlayIDs)
	targetIsShortPlay := shortPlays[target.CategoryID] || shortPlays[target.ParentID]
	prof := buildTargetProfile(target)

	type ranked struct {
		score int
		cand  RelatedCandidate
	}
	seen := make(map[int]bool, len(candidates))
	pool := make([]ranked, 0, len(candidates))

	for _, c := range candidates {
		if c.ID <= 0 || c.ID == target.ID || seen[c.ID] {
			continue
		}
		if strings.TrimSpace(c.Poster) == "" {
			continue
		}
		if excludeCats[c.CategoryID] || excludeCats[c.ParentID] {
			continue
		}
		if !targetIsShortPlay && (shortPlays[c.CategoryID] || shortPlays[c.ParentID]) {
			continue
		}
		seen[c.ID] = true
		pool = append(pool, ranked{score: scoreRelated(prof, c), cand: c})
	}

	slices.SortStableFunc(pool, func(a, b ranked) int {
		if c := cmp.Compare(b.score, a.score); c != 0 {
			return c
		}
		if c := cmp.Compare(b.cand.Hits, a.cand.Hits); c != 0 {
			return c
		}
		if c := cmp.Compare(parseYear(b.cand.Year), parseYear(a.cand.Year)); c != 0 {
			return c
		}
		return cmp.Compare(b.cand.ID, a.cand.ID)
	})

	if len(pool) > limit {
		pool = pool[:limit]
	}
	out := make([]Item, len(pool))
	for i, p := range pool {
		out[i] = p.cand.Item
	}
	return out
}

type targetProfile struct {
	target    RelatedTarget
	areas     []string
	classes   []string
	langs     []string
	actors    []string
	directors []string
	year      int
	animated  bool
	nameStem  string
}

func buildTargetProfile(t RelatedTarget) targetProfile {
	return targetProfile{
		target:    t,
		areas:     splitMetaTokens(t.Area, normalizeArea),
		classes:   splitMetaTokens(t.Class, normalizeSimple),
		langs:     splitMetaTokens(t.Lang, normalizeSimple),
		actors:    splitMetaTokens(t.Actor, normalizeSimple),
		directors: splitMetaTokens(t.Director, normalizeSimple),
		year:      parseYear(t.Year),
		animated:  isAnimatedMeta(t.CategoryID, t.ParentID, "", "", t.Class),
		nameStem:  titleStem(t.Name),
	}
}

func scoreRelated(p targetProfile, c RelatedCandidate) int { //nolint:cyclop,funlen // 基线遗留复杂度；拆分属业务重构，另排任务，本次不动业务逻辑
	score := 0

	// 1. 分类归属：子分类一致优先，同父分类次之，跨一级大类明显降权。
	if c.CategoryID == p.target.CategoryID && p.target.CategoryID > 0 {
		score += 28
	} else if c.ParentID > 0 && p.target.ParentID > 0 && c.ParentID == p.target.ParentID {
		score += 12
	} else if p.target.ParentID > 0 && c.ParentID > 0 {
		score -= 60
	}

	// 2. 动画/动漫 与 真人实拍强隔离：防止欧美/国产电影下面混出大批日漫 OVA。
	candAnim := isAnimatedMeta(c.CategoryID, c.ParentID, c.Category, c.ParentName, c.Class)
	if p.animated != candAnim {
		score -= 120
	} else if p.animated && candAnim {
		score += 24
	}

	// 3. 地区匹配：完全同地区权重最高，华语/欧美圈次之，明确异域降权。
	candAreas := splitMetaTokens(c.Area, normalizeArea)
	if len(p.areas) > 0 && len(candAreas) > 0 {
		if overlapCount(p.areas, candAreas) > 0 {
			score += 65
		} else if shareAreaCluster(p.areas, candAreas) {
			score += 22
		} else {
			score -= 32
		}
	}

	// 4. 题材标签 + 语言 + 主创重叠。
	if hits := overlapCount(p.classes, splitMetaTokens(c.Class, normalizeSimple)); hits > 0 {
		score += min(hits, 3) * 35
	}
	if overlapCount(p.langs, splitMetaTokens(c.Lang, normalizeSimple)) > 0 {
		score += 20
	}
	if overlapCount(p.directors, splitMetaTokens(c.Director, normalizeSimple)) > 0 {
		score += 55
	}
	if hits := overlapCount(p.actors, splitMetaTokens(c.Actor, normalizeSimple)); hits > 0 {
		score += min(hits, 2) * 28
	}

	// 5. 年代接近度 + 系列片名前缀。
	if p.year > 0 {
		if cy := parseYear(c.Year); cy > 0 {
			score += yearProximityScore(p.year, cy)
		}
	}
	if p.nameStem != "" && titleStem(c.Name) == p.nameStem {
		score += 22
	}

	// 6. 画质素材完整度与热度/评分修正（横图/简介/高分优先于空壳条目）。
	if strings.TrimSpace(c.Backdrop) != "" {
		score += 10
	}
	if strings.TrimSpace(c.Blurb) != "" {
		score += 4
	}
	if c.ScoreNum > 0 {
		score += min(int(c.ScoreNum*2), 20)
	}
	if c.Hits > 0 {
		score += min(c.Hits/10, 20)
	}
	return score
}

func yearProximityScore(y1, y2 int) int {
	diff := y1 - y2
	if diff < 0 {
		diff = -diff
	}
	switch {
	case diff <= 2:
		return 26
	case diff <= 6:
		return 18
	case diff <= 12:
		return 10
	case diff <= 24:
		return 3
	default:
		return -10
	}
}

func isAnimatedMeta(catID, parentID int, catName, parentName, class string) bool {
	if parentID == 6 || catID == 6 || catID == 17 {
		return true
	}
	for _, s := range []string{catName, parentName, class} {
		for _, kw := range []string{"动画", "动漫", "番剧", "国漫", "日漫", "anime"} {
			if strings.Contains(strings.ToLower(s), kw) {
				return true
			}
		}
	}
	return false
}

func shareAreaCluster(a, b []string) bool {
	return areaCluster(a[0]) != "" && areaCluster(a[0]) == areaCluster(b[0])
}

func areaCluster(area string) string {
	switch area {
	case "中国大陆", "香港", "台湾":
		return "chinese"
	case "美国", "英国", "加拿大", "澳大利亚":
		return "western-en"
	default:
		return ""
	}
}

func normalizeArea(raw string) string {
	s := normalizeSimple(raw)
	switch s {
	case "大陆", "内地", "中国", "中国内地", "国产":
		return "中国大陆"
	case "中国香港", "港台":
		return "香港"
	case "中国台湾":
		return "台湾"
	default:
		return s
	}
}

func normalizeSimple(raw string) string {
	return strings.TrimSpace(strings.ToLower(raw))
}

func splitMetaTokens(raw string, norm func(string) string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	replacer := strings.NewReplacer(",", " ", "，", " ", "/", " ", "、", " ", "|", " ", ";", " ")
	fields := strings.Fields(replacer.Replace(raw))
	out := make([]string, 0, len(fields))
	seen := make(map[string]bool, len(fields))
	for _, f := range fields {
		v := norm(f)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func overlapCount(a, b []string) int {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	set := make(map[string]bool, len(a))
	for _, v := range a {
		set[v] = true
	}
	n := 0
	for _, v := range b {
		if set[v] {
			n++
		}
	}
	return n
}

func parseYear(raw string) int {
	raw = strings.TrimSpace(raw)
	if len(raw) < 4 {
		return 0
	}
	y, err := strconv.Atoi(raw[:4])
	if err != nil || y < 1900 || y > 2100 {
		return 0
	}
	return y
}

func titleStem(name string) string {
	name = strings.TrimSpace(name)
	for _, sep := range []string{"：", ":", " ", "第"} {
		if idx := strings.Index(name, sep); idx > 0 {
			name = name[:idx]
		}
	}
	r := []rune(strings.TrimSpace(name))
	if len(r) < 2 {
		return ""
	}
	if len(r) > 4 {
		r = r[:4]
	}
	return strings.ToLower(string(r))
}

func makeIDSet(ids []int) map[int]bool {
	m := make(map[int]bool, len(ids))
	for _, id := range ids {
		if id > 0 {
			m[id] = true
		}
	}
	return m
}
