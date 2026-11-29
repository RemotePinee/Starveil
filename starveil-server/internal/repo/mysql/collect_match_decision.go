package mysql

import (
	"context"
	"strings"
)

// matchRow 是候选作品在匹配阶段需要的列。
type matchRow struct {
	vodID      int
	actor      string
	director   string
	root       int
	status     string
	legacy     bool
	sameSource bool
	// doubanID 是候选作品已记录的豆瓣 id（0=未知）。
	doubanID int
}

// matchDecision 是首采匹配的结论：
//
//	alias 非空 → 同源重复，记别名；
//	auto  非空 → 跨源强匹配，挂线路；
//	pairs  → 同源多候选之间本来就是重复，落候选表等人工并表；
//	weak   → 建新卡后落跨源候选。
type matchDecision struct {
	alias *matchCandidate
	auto  *matchCandidate
	pairs [][2]int
	weak  []matchCandidate
}

// findMatch 的优先级：同源重复 > 跨源强匹配 > 候选/新建。
//
// 同源（该 source_site_id 已绑过这部作品）按 owner 口径一律视为重复：
// 唯一候选直接记别名，不要求演员交集/分类根；多个候选把这几部作品互相入候选表，
// 新条目仍指向 id 最小的那个，不新建卡。
func (r *CollectRepo) findMatch(ctx context.Context, in VodUpsert) (matchDecision, error) {
	year := strings.TrimSpace(in.Year)
	// 有豆瓣 id 时不需要片名/年份：id 本身就是身份；两者都缺才跳过匹配。
	if in.DoubanID <= 0 && (normalizedName(in.Name) == "" || year == "") {
		return matchDecision{}, nil
	}
	root, err := r.categoryRoot(ctx, in.CategoryID)
	if err != nil {
		return matchDecision{}, err
	}
	cands, err := r.matchCandidates(ctx, in, year)
	if err != nil {
		return matchDecision{}, err
	}
	return classifyCandidates(cands, root, in), nil
}

// classifyCandidates 把候选分成：同源重复、跨源强匹配、待确认。
// 同源优先（owner 口径：同源=重复），其次唯一强匹配，其余进候选表。
func classifyCandidates(cands []matchRow, root int, in VodUpsert) matchDecision {
	var (
		d      matchDecision
		same   []matchCandidate
		cross  []matchCandidate
		strong []matchCandidate
		review []matchCandidate
	)
	for _, c := range cands {
		mc := matchCandidate{
			vodID: c.vodID, sameSource: c.sameSource,
			hits: castOverlap(c.actor, c.director, in.Actor, in.Director),
		}
		mc.score = candidateScore(mc.hits)
		if c.sameSource {
			same = append(same, mc)
			continue
		}
		// 豆瓣 id 是比片名更强的身份：相同即同一部，不再看分类根/演职；
		// 两边都有 id 但不同则视为冲突，只进人工复核，绝不自动挂。
		if handled, ok, reason := idVerdict(c, in); handled {
			mc.reason = reason
			if ok {
				strong = append(strong, mc)
			} else {
				review = append(review, mc)
			}
			continue
		}
		if root != 0 && c.root != root {
			// 分类根不同不自动并（可能是纪录片/剧集同名），但必须落候选：
			// 直接丢弃会让这类重复永远不出现在人工复核里。
			mc.reason = "category_mismatch"
			review = append(review, mc)
			continue
		}
		cross = append(cross, mc)
		if mc.hits > 0 && c.status == "published" && !c.legacy {
			strong = append(strong, mc)
		}
	}
	if len(same) > 0 {
		d.alias = &same[0]
		d.pairs = samePairs(same)
		return d
	}
	if len(strong) == 1 {
		d.auto = &strong[0]
		return d
	}
	d.weak = append(cross, review...)
	return d
}

// idVerdict 处理「双方都有豆瓣 id」的身份判定。
//
// handled=false 表示至少一侧没有 id，交给片名/年份继续判断；
// ok=true 才允许自动挂载（要求候选 published 且非 legacy_sparse）。
func idVerdict(c matchRow, in VodUpsert) (handled, ok bool, reason string) {
	if in.DoubanID <= 0 || c.doubanID <= 0 {
		return false, false, ""
	}
	if c.doubanID != in.DoubanID {
		return true, false, "douban_id_conflict"
	}
	if c.status == "published" && !c.legacy {
		return true, true, "douban_id"
	}
	return true, false, "douban_id_unpublished"
}

// samePairs 把同源多候选两两配对，供后台并表。
func samePairs(same []matchCandidate) [][2]int {
	pairs := make([][2]int, 0, len(same)*(len(same)-1)/2)
	for i := range same {
		for j := i + 1; j < len(same); j++ {
			pairs = append(pairs, [2]int{same[i].vodID, same[j].vodID})
		}
	}
	return pairs
}

// matchCandidate 是候选作品的匹配结果。
type matchCandidate struct {
	vodID      int
	sameSource bool
	hits       int
	score      int
	// reason 是落候选时的证据标签：weak（演职无交集）/ category_mismatch（分类根不同）。
	reason string
}
