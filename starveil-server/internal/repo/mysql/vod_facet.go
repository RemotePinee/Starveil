package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

const (
	// facetLimit 是城市/语言/题材这类维度的候选上限：它们是有限集合，
	// 20 个足够覆盖真实分布，再多筛选条也滚不动。
	facetLimit = 20
	// facetLimitYear 单独放宽：年份是无限增长的维度，按 20 截断几年后
	// 新片就会把老片挤掉，而「按年份找老片」正是筛选最常见的用法。
	facetLimitYear = 50
)

type facetDim struct {
	column     string
	byValueAsc bool // false: 按数量倒序、值正序；true: 年份按值倒序
	limit      int
	add        func(ext *vod.CategoryExtend, value string)
}

type facetItem struct {
	value string
	count int
}

// CategoryFacets 按分类聚合库内真实的四维取值分布（兼容 MySQL 5.7 与 8.0）。
//
// 数据库层只按 (category_id, *_list) 去重计数，把各维度的 JSON 数组展开、排序与
// 截断放在 Go 侧完成，不再依赖 MySQL 8.0.4+ 专属的 JSON_TABLE。
func (r *VodRepo) CategoryFacets(ctx context.Context) (map[int]vod.CategoryExtend, error) {
	dims := []facetDim{
		{
			column: "area_list",
			limit:  facetLimit,
			add:    func(e *vod.CategoryExtend, v string) { e.Area = append(e.Area, v) },
		},
		{
			column:     "year_list",
			byValueAsc: true,
			limit:      facetLimitYear,
			add:        func(e *vod.CategoryExtend, v string) { e.Year = append(e.Year, v) },
		},
		{
			column: "class_list",
			limit:  facetLimit,
			add:    func(e *vod.CategoryExtend, v string) { e.Class = append(e.Class, v) },
		},
		{
			column: "lang_list",
			limit:  facetLimit,
			add:    func(e *vod.CategoryExtend, v string) { e.Lang = append(e.Lang, v) },
		},
	}
	out := make(map[int]vod.CategoryExtend, 64)
	for _, d := range dims {
		if err := r.fillFacet(ctx, d, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func facetSQL(column string) string {
	return "SELECT v.category_id, v." + column + ", COUNT(*) AS n FROM vod v" +
		" WHERE v.status = 'published' AND v.deleted_at IS NULL" +
		" AND v.category_id > 0 AND v." + column + " IS NOT NULL AND v." + column + " <> ''" +
		" GROUP BY v.category_id, v." + column
}

func (r *VodRepo) fillFacet(ctx context.Context, d facetDim, facets map[int]vod.CategoryExtend) error {
	//nolint:gosec // column 仅来自 CategoryFacets 固定白名单常量
	rows, err := r.db.db.QueryContext(ctx, facetSQL(d.column))
	if err != nil {
		return fmt.Errorf("mysql: 查询 %s 候选值失败: %w", d.column, err)
	}
	counts, err := scanFacetCounts(d.column, rows)
	if err != nil {
		return err
	}
	applyFacetDim(d, counts, facets)
	return nil
}

func scanFacetCounts(column string, rows *sql.Rows) (map[int]map[string]int, error) {
	defer func() { _ = rows.Close() }()

	counts := make(map[int]map[string]int, 32)
	for rows.Next() {
		var (
			categoryID int
			raw        string
			n          int
		)
		if err := rows.Scan(&categoryID, &raw, &n); err != nil {
			return nil, fmt.Errorf("mysql: 扫描 %s 候选值失败: %w", column, err)
		}
		accumulateFacetRow(counts, categoryID, raw, n)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历 %s 候选值失败: %w", column, err)
	}
	return counts, nil
}

func accumulateFacetRow(counts map[int]map[string]int, categoryID int, rawJSON string, n int) {
	if categoryID <= 0 || n <= 0 {
		return
	}
	var vals []string
	if err := json.Unmarshal([]byte(rawJSON), &vals); err != nil || len(vals) == 0 {
		return
	}
	bucket := counts[categoryID]
	if bucket == nil {
		bucket = make(map[string]int, len(vals))
		counts[categoryID] = bucket
	}
	for _, v := range vals {
		if v != "" {
			bucket[v] += n
		}
	}
}

func applyFacetDim(d facetDim, counts map[int]map[string]int, facets map[int]vod.CategoryExtend) {
	for categoryID, bucket := range counts {
		items := sortFacetItems(bucket, d.byValueAsc, d.limit)
		ext := facets[categoryID]
		for _, it := range items {
			d.add(&ext, it.value)
		}
		facets[categoryID] = ext
	}
}

func sortFacetItems(bucket map[string]int, byValueDesc bool, limit int) []facetItem {
	items := make([]facetItem, 0, len(bucket))
	for v, c := range bucket {
		items = append(items, facetItem{value: v, count: c})
	}
	sort.Slice(items, func(i, j int) bool {
		if byValueDesc {
			return items[i].value > items[j].value
		}
		if items[i].count != items[j].count {
			return items[i].count > items[j].count
		}
		return items[i].value < items[j].value
	})
	if limit > 0 && len(items) > limit {
		items = items[:limit]
	}
	return items
}
