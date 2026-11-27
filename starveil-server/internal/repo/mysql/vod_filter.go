package mysql

import (
	"context"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

/*
 * 这个文件只放「把 vod.Filter 翻译成 SQL 条件」的逻辑。
 *
 * 从 vod.go 拆出来的直接原因：vod.go 已经贴着 450 行上限，而「排除某些分类」
 * （新片预告）必须加在这里。更实际的理由是条件构造与查询执行本来就该分开——
 * 改过滤规则的人不需要先翻一遍 List / Detail / Related。
 */

// expandFilter 把分类过滤展开成「自己 + 所有后代」，排除列表同理。
func (r *VodRepo) expandFilter(ctx context.Context, f vod.Filter) vod.Filter {
	if f.CategoryID <= 0 && len(f.TypeIDs) == 0 && len(f.ExcludeCategoryIDs) == 0 {
		return f
	}
	all, err := r.Categories(ctx)
	if err != nil || len(all) == 0 {
		return f
	}
	// CategoryID 与 TypeIDs 合并成一次 IN，避免两段条件互相削弱
	include := make([]int, 0, 8)
	if f.CategoryID > 0 {
		include = append(include, f.CategoryID)
	}
	include = append(include, f.TypeIDs...)

	f.CategoryID = 0
	f.TypeIDs = expandCategoryIDs(all, include)
	f.ExcludeCategoryIDs = expandCategoryIDs(all, f.ExcludeCategoryIDs)
	return f
}

// expandCategoryIDs 把一批分类 id 展开成「它们自己 + 所有后代」，保序去重。
func expandCategoryIDs(all []vod.Category, ids []int) []int {
	if len(ids) == 0 {
		return nil
	}
	out := make([]int, 0, len(ids))
	seen := make(map[int]bool, len(ids))
	for _, id := range ids {
		list := vod.ExpandCategories(all, id)
		if len(list) == 0 {
			list = []int{id}
		}
		for _, v := range list {
			if seen[v] {
				continue
			}
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// vodWhere 把过滤条件翻译成 SQL 片段与参数（单测与无 vod_facet_tag 降级路径共用）。
func vodWhere(ctx context.Context, db *DB, f vod.Filter) (string, []any) {
	_, _, where, args := vodFilterSQL(ctx, db, f)
	return where, args
}

// vodFilterSQL 构造列表/计数共用的 JOIN 与 WHERE 片段。
//
// 当 vod_facet_tag 就绪时，地区/年份/语言/题材转为对倒排索引表的 INNER JOIN（主键 (dim, val, vod_id)）：
// MySQL 5.7 优化器可以自由选择先走高区分度筛选词、还是先走排序索引，消除 32 万行 JSON_CONTAINS 全表扫。
// **只拼常量**：表别名、列名与操作符全部写死，所有输入值走占位符。
func vodFilterSQL(ctx context.Context, db *DB, f vod.Filter) (string, []any, string, []any) {
	var whereBuf strings.Builder
	whereArgs := make([]any, 0, 8)

	if f.CategoryID > 0 {
		whereBuf.WriteString(" AND v.category_id = ?")
		whereArgs = append(whereArgs, f.CategoryID)
	}
	if len(f.TypeIDs) > 0 {
		whereBuf.WriteString(" AND v.category_id IN (" + placeholders(len(f.TypeIDs)) + ")")
		for _, id := range f.TypeIDs {
			whereArgs = append(whereArgs, id)
		}
	}
	if len(f.ExcludeCategoryIDs) > 0 {
		whereBuf.WriteString(" AND v.category_id NOT IN (" + placeholders(len(f.ExcludeCategoryIDs)) + ")")
		for _, id := range f.ExcludeCategoryIDs {
			whereArgs = append(whereArgs, id)
		}
	}
	if f.Keyword != "" {
		// 中文 >=2 字走 ngram 全文索引，单字回退 LIKE（详见 vod_search.go）
		cond, arg := nameSearch("v", f.Keyword, wantFulltext(f.Keyword) && fulltextReady(ctx, db))
		whereBuf.WriteString(" AND " + cond)
		whereArgs = append(whereArgs, arg)
	}

	var joinBuf strings.Builder
	var joinArgs []any
	if facetTagsReady(ctx, db) {
		appendTagJoin(&joinBuf, &joinArgs, "vt_area", facetDimArea, f.Area)
		appendTagJoin(&joinBuf, &joinArgs, "vt_year", facetDimYear, f.Year)
		appendTagJoin(&joinBuf, &joinArgs, "vt_lang", facetDimLang, f.Lang)
		appendTagJoin(&joinBuf, &joinArgs, "vt_class", facetDimClass, f.Class)
	} else {
		appendValueFilter(&whereBuf, &whereArgs, "v.area_list", f.Area)
		appendValueFilter(&whereBuf, &whereArgs, "v.year_list", f.Year)
		appendValueFilter(&whereBuf, &whereArgs, "v.lang_list", f.Lang)
		appendValueFilter(&whereBuf, &whereArgs, "v.class_list", f.Class)
	}
	return joinBuf.String(), joinArgs, whereBuf.String(), whereArgs
}

func appendTagJoin(sb *strings.Builder, args *[]any, alias string, dim uint8, value string) {
	if value == "" {
		return
	}
	sb.WriteString(" INNER JOIN vod_facet_tag " + alias + " ON " + alias + ".vod_id = v.id AND " +
		alias + ".dim = ? AND " + alias + ".val = ?")
	*args = append(*args, dim, value)
}

func appendValueFilter(sb *strings.Builder, args *[]any, column, value string) {
	if value == "" {
		return
	}
	sb.WriteString(" AND JSON_CONTAINS(IF(JSON_VALID(" + column + "), " + column + ", JSON_ARRAY()), JSON_QUOTE(?))")
	*args = append(*args, value)
}

// escapeLike 转义 LIKE 的通配符，避免用户输入 "%" 变成"匹配全部"。
func escapeLike(s string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(s)
}
