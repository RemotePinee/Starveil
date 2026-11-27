package mysql

import (
	"slices"
	"strings"
	"testing"
)

func TestPickFallbackRankVodsOrderAndSanity(t *testing.T) {
	seen := map[int]bool{900: true}
	candidates := []rankFallbackCandidate{
		{row: RankRow{VodID: 900, Name: "已在真实播放榜", Poster: "a.jpg"}, year: "2026"},
		{row: RankRow{VodID: 901, Name: "缺封面大片", Poster: "   ", Hits: 999, Score: 9.5}, year: "2026"},
		{row: RankRow{VodID: 902, Name: "未来错别年", Poster: "b.jpg"}, year: "2066"},
		{row: RankRow{VodID: 903, Name: "三位错别年", Poster: "c.jpg"}, year: "209"},
		{row: RankRow{VodID: 904, Name: "五位错别年", Poster: "d.jpg"}, year: "19987"},
		{row: RankRow{VodID: 905, Name: "无年份老条目", Poster: "e.jpg"}, year: ""},
		{row: RankRow{VodID: 906, Name: "1993冷门", Poster: "f.jpg"}, year: "1993"},
		{row: RankRow{VodID: 907, Name: "2025新片", Poster: "g.jpg"}, year: "2025"},
		{row: RankRow{VodID: 908, Name: "2026新片旧ID", Poster: "h.jpg"}, year: "2026"},
		{row: RankRow{VodID: 909, Name: "2026新片新ID", Poster: "i.jpg"}, year: "2026"},
		{row: RankRow{VodID: 910, Name: "高评分老片", Poster: "j.jpg", Score: 8.8}, year: "2008"},
		{row: RankRow{VodID: 911, Name: "高热度老片", Poster: "k.jpg", Hits: 120}, year: "2001"},
	}

	got := pickFallbackRankVods(candidates, []RankRow{{VodID: 1, Name: "已有1"}}, seen, 7, 2026)
	var ids []int
	for _, item := range got {
		ids = append(ids, item.VodID)
	}
	want := []int{
		1,   // 已有真实播放榜保留在最前
		911, // hits=120 严格最高
		910, // score=8.8 次之
		909, // 2026 + 更高 ID
		908, // 2026 + 较低 ID
		907, // 2025
		906, // 1993（合理年份仍高于错别年份和空年份）
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("兜底排序不对: got=%v want=%v", ids, want)
	}
}

func TestPickFallbackRankVodsMicrodramaNoYearFallsBackToIDDesc(t *testing.T) {
	candidates := []rankFallbackCandidate{
		{row: RankRow{VodID: 10, Name: "早剧", Poster: "1.jpg"}},
		{row: RankRow{VodID: 30, Name: "最新剧", Poster: "2.jpg"}},
		{row: RankRow{VodID: 20, Name: "次新剧", Poster: "3.jpg"}},
	}
	got := pickFallbackRankVods(candidates, nil, map[int]bool{}, 3, 2026)
	var ids []int
	for _, item := range got {
		ids = append(ids, item.VodID)
	}
	if !slices.Equal(ids, []int{30, 20, 10}) {
		t.Fatalf("无年份短剧应按 id 倒序: got=%v", ids)
	}
}

func TestBuildRankFallbackVodsQuerySingleCategory(t *testing.T) {
	sqlText, args := buildRankFallbackVodsQuery([]int{14}, 36, 70)
	if strings.Contains(sqlText, "UNION ALL") {
		t.Fatalf("单分类不应使用 UNION ALL: %s", sqlText)
	}
	if len(args) != 2 || args[0] != 14 || args[1] != 70 {
		t.Fatalf("单分类参数不对: %+v", args)
	}
}
