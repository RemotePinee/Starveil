package mysql

import (
	"slices"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/home"
	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

func TestBlockVodsQueryCompatibleWithMySQL57(t *testing.T) {
	sqlText, args := blockVodsQuery(home.SlotHome, 3)
	upper := strings.ToUpper(sqlText)
	for _, forbidden := range []string{"ROW_NUMBER", "OVER (", "OVER("} {
		if strings.Contains(upper, forbidden) {
			t.Fatalf("首页区块查询不应依赖 MySQL 8 语法 %s: %s", forbidden, sqlText)
		}
	}
	if len(args) != 2 || args[0] != "home" || args[1] != 3 {
		t.Fatalf("参数不对: %+v", args)
	}
}

func TestResolveCategoryRootsAndRankBuilders(t *testing.T) {
	parents := map[int]int{
		1:  0,
		11: 1,
		12: 11, // 三级子分类
		2:  0,
		99: 999, // 断链父分类，不应进树
		50: 51,
		51: 50, // 环路防御
	}
	names := map[int]string{1: "电影", 11: "动作", 12: "港台", 2: "短剧", 99: "孤儿", 50: "环A", 51: "环B"}
	roots := resolveCategoryRoots(parents, names)

	if roots[1] != (rootCategory{id: 1, name: "电影"}) ||
		roots[11] != (rootCategory{id: 1, name: "电影"}) ||
		roots[12] != (rootCategory{id: 1, name: "电影"}) {
		t.Fatalf("多层分类未归到根分类: %+v", roots)
	}
	if _, ok := roots[99]; ok {
		t.Fatalf("断链分类不应解析成功")
	}
	if _, ok := roots[50]; ok {
		t.Fatalf("环路分类不应解析成功")
	}

	childs := rootChildIDs(roots, 1)
	if !slices.Equal(childs, []int{1, 11, 12}) {
		t.Fatalf("子分类集合不对: %v", childs)
	}

	buckets := topRootBuckets(roots, map[int]int{11: 10, 12: 20, 2: 5}, 1)
	if len(buckets) != 1 || buckets[0].rootID != 1 || buckets[0].plays != 30 {
		t.Fatalf("根分类汇聚/截断不对: %+v", buckets)
	}

	topSQL, topArgs := buildTopByHeatQuery(childs, 7, 20, 5)
	for _, forbidden := range []string{"WITH RECURSIVE", "ROW_NUMBER", "OVER("} {
		if strings.Contains(strings.ToUpper(topSQL), forbidden) {
			t.Fatalf("TopByHeat 不应包含 MySQL 8 语法 %s", forbidden)
		}
	}
	if len(topArgs) != 6 {
		t.Fatalf("TopByHeat 参数个数不对: %+v", topArgs)
	}

	catSQL, catArgs := buildRankRootVodsQuery(childs, 10, 7)
	for _, forbidden := range []string{"WITH RECURSIVE", "ROW_NUMBER", "OVER(", "LEFT JOIN"} {
		if strings.Contains(strings.ToUpper(catSQL), forbidden) {
			t.Fatalf("RankRootVods 不应包含慢/高版本语法 %s: %s", forbidden, catSQL)
		}
	}
	if !strings.Contains(catSQL, "d.day > CURDATE() - INTERVAL ? DAY") || len(catArgs) != 5 {
		t.Fatalf("RankRootVods 时间窗或参数不对: args=%+v sql=%s", catArgs, catSQL)
	}

	latestSQL, latestArgs := buildRankFallbackVodsQuery(childs, 36, 70)
	if !strings.Contains(latestSQL, "UNION ALL") ||
		!strings.Contains(latestSQL, "ORDER BY hits DESC, score DESC, year DESC, id DESC") ||
		len(latestArgs) != len(childs)*2+1 {
		t.Fatalf("多分类补齐 SQL 不符预期: args=%+v sql=%s", latestArgs, latestSQL)
	}
}

func TestVodFacetGoAggregationMySQL57Compat(t *testing.T) {
	sqlText := facetSQL("area_list")
	if strings.Contains(strings.ToUpper(sqlText), "JSON_TABLE") {
		t.Fatalf("facetSQL 不应使用 JSON_TABLE: %s", sqlText)
	}

	counts := make(map[int]map[string]int)
	accumulateFacetRow(counts, 1, `["中国大陆","美国"]`, 5)
	accumulateFacetRow(counts, 1, `["美国","日本"]`, 3)
	accumulateFacetRow(counts, 1, `{broken-json`, 10)
	accumulateFacetRow(counts, 1, `[""]`, 10)
	accumulateFacetRow(counts, 0, `["无分类"]`, 10)

	facets := make(map[int]vod.CategoryExtend)
	applyFacetDim(facetDim{
		column: "area_list",
		limit:  2,
		add:    func(e *vod.CategoryExtend, v string) { e.Area = append(e.Area, v) },
	}, counts, facets)

	if _, hasZero := facets[0]; hasZero {
		t.Fatalf("category_id=0 不应生成筛选项")
	}
	if !slices.Equal(facets[1].Area, []string{"美国", "中国大陆"}) {
		t.Fatalf("地区排序或截断不符: %v", facets[1].Area)
	}

	yearCounts := make(map[int]map[string]int)
	accumulateFacetRow(yearCounts, 2, `["2020","2026","2024"]`, 1)
	applyFacetDim(facetDim{
		column:     "year_list",
		byValueAsc: true,
		limit:      2,
		add:        func(e *vod.CategoryExtend, v string) { e.Year = append(e.Year, v) },
	}, yearCounts, facets)
	if !slices.Equal(facets[2].Year, []string{"2026", "2024"}) {
		t.Fatalf("年份按值倒序/截断不符: %v", facets[2].Year)
	}
}
