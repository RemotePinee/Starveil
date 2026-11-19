package mysql

import (
	"context"
	"database/sql"
	"fmt"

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

// facetDim 是一个可聚合的维度：展开哪一列、怎么排序、每个分类留几个候选值、
// 写回 CategoryExtend 的哪一项。
type facetDim struct {
	column string
	order  string
	limit  int
	add    func(ext *vod.CategoryExtend, value string)
}

// CategoryFacets 按分类聚合库内真实的四维取值分布。
//
// 这是"运营没配 extend_filter"时的兜底：不兜的话客户端拿不到候选值，
// 筛选页的地区 / 年份 / 题材 / 语言四行会整行不渲染，只剩分类本身。
//
// 为什么是四条查询而不是一条：四个维度交叉后的分组行数是相乘关系，
// 一条 GROUP BY (category_id, area, year, class, lang) 要先建一张行数不可控的
// 临时表；四条各自只展开一列，分组数上限是"分类数 × 该列取值数"，
// 再叠加分维上限截断，结果集规模是确定的。
//
// 为什么用 JSON_TABLE 而不是 GROUP BY 原文：vod.area 这类列存的是源站的多值串
// （`中国大陆,美国`），按原文分组只会把整串当成一个取值，筛选页就会多出
// "中国大陆,美国" 这种按钮，而点下去匹配的却是规范化副本里的单个元素，等于筛不出东西。
// 四条 *_list 是写入时算好的 JSON 数组，JSON_TABLE 把数组展开成"一元素一行"，
// 聚出来的才是候选值本身，也才和筛选侧的 JSON_CONTAINS 口径一致。
func (r *VodRepo) CategoryFacets(ctx context.Context) (map[int]vod.CategoryExtend, error) {
	// 地区 / 题材 / 语言按片数倒序：先给用户看到"这里真有片子"的值；
	// 年份按值倒序：年份本身就是时间轴，新的在前才符合预期。
	dims := []facetDim{
		{
			column: "area_list",
			order:  "COUNT(*) DESC, jt.v ASC",
			limit:  facetLimit,
			add:    func(e *vod.CategoryExtend, v string) { e.Area = append(e.Area, v) },
		},
		{
			column: "year_list",
			order:  "jt.v DESC",
			limit:  facetLimitYear,
			add:    func(e *vod.CategoryExtend, v string) { e.Year = append(e.Year, v) },
		},
		{
			column: "class_list",
			order:  "COUNT(*) DESC, jt.v ASC",
			limit:  facetLimit,
			add:    func(e *vod.CategoryExtend, v string) { e.Class = append(e.Class, v) },
		},
		{
			column: "lang_list",
			order:  "COUNT(*) DESC, jt.v ASC",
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

// fillFacet 跑一个维度的聚合，把结果按分类灌进 facets。
func (r *VodRepo) fillFacet(ctx context.Context, d facetDim, facets map[int]vod.CategoryExtend) error {
	// JSON_TABLE 按路径 '$[*]' 遍历数组，一个元素出一行，聚合才是"按取值"而不是"按整串"。
	//
	// IF(JSON_VALID(...)) 而不是裸列：JSON_TABLE 是 FROM 的一部分，展开发生在 WHERE 之前，
	// 所以只在 WHERE 里过滤脏值来不及——一列非 NULL 但不是合法 JSON 的文本（空串、
	// 半截 JSON）会让整条查询抛 3141，整个分类接口跟着 500。脏行展开成空数组即 0 行。
	//
	//nolint:gosec // 拼接的只有 dims 里的常量列名、JSON_TABLE 模板与排序片段，没有外部输入
	text := "SELECT v.category_id, jt.v AS facet_value, COUNT(*) AS n FROM vod v" +
		" JOIN JSON_TABLE(IF(JSON_VALID(v." + d.column + "), v." + d.column + ", JSON_ARRAY()), '$[*]'" +
		" COLUMNS(v VARCHAR(64) PATH '$')) AS jt" +
		" WHERE v.status = 'published' AND v.deleted_at IS NULL" +
		" GROUP BY v.category_id, jt.v" +
		" ORDER BY v.category_id, " + d.order
	rows, err := r.db.db.QueryContext(ctx, text)
	if err != nil {
		return fmt.Errorf("mysql: 查询 %s 候选值失败: %w", d.column, err)
	}
	return scanFacet(d, rows, facets)
}

// scanFacet 逐行收值。
//
// 截断只能放在 Go 侧：LIMIT 作用于整个结果集，而这里要的是"每个分类各留
// 该维度的上限个"，前面的排序已经保证先到的是该分类该维度的前 N 个值。
// 上限按维度取（年份走 facetLimitYear），所以这里不再读全局常量。
func scanFacet(d facetDim, rows *sql.Rows, facets map[int]vod.CategoryExtend) error {
	defer func() { _ = rows.Close() }()

	kept := make(map[int]int, len(facets))
	for rows.Next() {
		var (
			categoryID int
			value      string
			films      int // 第三列 COUNT(*)：只参与 SQL 侧排序，读出来即丢弃
		)
		if err := rows.Scan(&categoryID, &value, &films); err != nil {
			return fmt.Errorf("mysql: 扫描 %s 候选值失败: %w", d.column, err)
		}
		// category_id = 0 是采集时没归类的片子，不该成为任何分类的筛选项。
		if categoryID <= 0 || kept[categoryID] >= d.limit {
			continue
		}
		kept[categoryID]++
		ext := facets[categoryID]
		d.add(&ext, value)
		facets[categoryID] = ext
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("mysql: 遍历 %s 候选值失败: %w", d.column, err)
	}
	return nil
}
