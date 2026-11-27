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
	dim        uint8
	column     string
	byValueAsc bool // false: 按数量倒序、值正序；true: 年份按值倒序
	limit      int
	add        func(ext *vod.CategoryExtend, value string)
}

type facetItem struct {
	value string
	count int
}

func defaultFacetDims() []facetDim {
	return []facetDim{
		{
			dim:    facetDimArea,
			column: "area_list",
			limit:  facetLimit,
			add:    func(e *vod.CategoryExtend, v string) { e.Area = append(e.Area, v) },
		},
		{
			dim:        facetDimYear,
			column:     "year_list",
			byValueAsc: true,
			limit:      facetLimitYear,
			add:        func(e *vod.CategoryExtend, v string) { e.Year = append(e.Year, v) },
		},
		{
			dim:    facetDimClass,
			column: "class_list",
			limit:  facetLimit,
			add:    func(e *vod.CategoryExtend, v string) { e.Class = append(e.Class, v) },
		},
		{
			dim:    facetDimLang,
			column: "lang_list",
			limit:  facetLimit,
			add:    func(e *vod.CategoryExtend, v string) { e.Lang = append(e.Lang, v) },
		},
	}
}

// CategoryFacets 按分类聚合库内真实的四维取值分布（兼容 MySQL 5.7 与 8.0）。
//
// vod_facet_tag 就绪后直接走单条紧凑索引聚合（毫秒级）；未就绪时退回按列分组聚合。
func (r *VodRepo) CategoryFacets(ctx context.Context) (map[int]vod.CategoryExtend, error) {
	dims := defaultFacetDims()
	if facetTagsReady(ctx, r.db) {
		return r.categoryFacetsFromTags(ctx, dims)
	}
	out := make(map[int]vod.CategoryExtend, 64)
	for _, d := range dims {
		if err := r.fillFacet(ctx, d, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (r *VodRepo) categoryFacetsFromTags(ctx context.Context, dims []facetDim) (map[int]vod.CategoryExtend, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT v.category_id, vt.dim, vt.val, COUNT(*) AS n
FROM vod_facet_tag vt
JOIN vod v ON v.id = vt.vod_id
WHERE vt.dim > 0 AND v.status = 'published' AND v.deleted_at IS NULL AND v.category_id > 0
GROUP BY v.category_id, vt.dim, vt.val`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 从维度索引聚合失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	byDim := make(map[uint8]map[int]map[string]int, 4)
	for rows.Next() {
		var (
			catID, n int
			dim      uint8
			val      string
		)
		if err := rows.Scan(&catID, &dim, &val, &n); err != nil {
			return nil, fmt.Errorf("mysql: 扫描维度索引失败: %w", err)
		}
		if catID <= 0 || val == "" || n <= 0 {
			continue
		}
		dimMap := byDim[dim]
		if dimMap == nil {
			dimMap = make(map[int]map[string]int, 32)
			byDim[dim] = dimMap
		}
		bucket := dimMap[catID]
		if bucket == nil {
			bucket = make(map[string]int, 16)
			dimMap[catID] = bucket
		}
		bucket[val] += n
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历维度索引失败: %w", err)
	}

	out := make(map[int]vod.CategoryExtend, 64)
	for _, d := range dims {
		if counts := byDim[d.dim]; len(counts) > 0 {
			applyFacetDim(d, counts, out)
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
