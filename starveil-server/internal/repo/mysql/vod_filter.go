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
//
// 分类是树：采集绑到子分类，父分类必须能看到这些片子。
// 排除也是同一条道理——运营配的预告分类可能是父分类，只排自己会把子分类的片子
// 漏出去，「新片预告」就又会出现在片库的「全部」里。
//
// 查一次分类表（几十行）换掉逐层递归，比在 SQL 里写闭包查询清楚得多。
// 查询失败时退回原值——宁可只看到当前分类，也不要整页报错。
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
//
// 查不到的分类（已删除但配置里还留着）按它自己算，与原来的行为一致：
// 过滤条件少一项，好过让整页查询落空。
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

// vodWhere 把过滤条件翻译成 SQL 片段与参数。
//
// **只拼常量**：列名与操作符都写死，值走占位符；排序方向来自 domain 的白名单。
func vodWhere(f vod.Filter) (string, []any) {
	var sb strings.Builder
	args := make([]any, 0, 8)

	if f.CategoryID > 0 {
		sb.WriteString(" AND v.category_id = ?")
		args = append(args, f.CategoryID)
	}
	if len(f.TypeIDs) > 0 {
		sb.WriteString(" AND v.category_id IN (" + placeholders(len(f.TypeIDs)) + ")")
		for _, id := range f.TypeIDs {
			args = append(args, id)
		}
	}
	// 排除放在包含之后：两者同时出现时（调用方要"除预告以外的这个分类"），
	// SQL 语义是交集，正是需要的效果。
	if len(f.ExcludeCategoryIDs) > 0 {
		sb.WriteString(" AND v.category_id NOT IN (" + placeholders(len(f.ExcludeCategoryIDs)) + ")")
		for _, id := range f.ExcludeCategoryIDs {
			args = append(args, id)
		}
	}
	if f.Keyword != "" {
		sb.WriteString(" AND v.name LIKE ?")
		args = append(args, "%"+escapeLike(f.Keyword)+"%")
	}
	appendValueFilter(&sb, &args, "v.area_list", f.Area)
	appendValueFilter(&sb, &args, "v.year_list", f.Year)
	appendValueFilter(&sb, &args, "v.lang_list", f.Lang)
	appendValueFilter(&sb, &args, "v.class_list", f.Class)
	return sb.String(), args
}

// appendValueFilter 在运行时追加一个多值字段的成员判断。
//
// vod.area 这类列存的是源站原文（`中国大陆,美国`），选「美国」时用 = 永远匹配不到
// 合拍片；匹配的是写入时生成的规范化副本 area_list（JSON 数组），
// 成员判断走 JSON_CONTAINS。
//
// 两个兜底层都不能省：
//   - COALESCE/IF 处理「还没回填的历史行」（NULL）与「写坏成空串的行」——
//     JSON_CONTAINS 遇到 NULL 返回 NULL（WHERE 里等于不匹配），遇到非法 JSON 文本
//     却会直接抛 3141，让整个列表接口 500。用 JSON_VALID 先判一次，脏行当没配。
//   - 这两列本来就用不上索引（JSON_CONTAINS 不走 B-tree），多一次校验不改变代价。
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
