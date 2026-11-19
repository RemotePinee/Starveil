package vod

import (
	"encoding/json"
	"strings"
)

/*
	分类筛选维度（category.extend_filter）。

	背景：客户端片库筛选页有四行「地区 / 年份 / 题材 / 语言」，候选值来自苹果CMS 的
	mac_type.type_extend。新后端把这列原样搬进 category.extend_filter（见
	migrations/0005_content.sql），但采集与后台都不写它，`v1.vod/types` 也因此一直出 null ——
	客户端「候选为空整行不渲染」的规则把四行全吞掉，页面上只剩分类与子分类。

	这里只负责两件事：把那一列解析成四个维度，以及把后台填的四个逗号串写回去。
	「没配的维度回退到库内真实数据」的决策在 service 层，不在本文件。
*/

// CategoryExtend 是分类的四维筛选候选值。
//
// 顺序即展示顺序：运营按「常看的排前面」配，这里不重排。
type CategoryExtend struct {
	Area  []string
	Year  []string
	Class []string
	Lang  []string
}

// Empty 报告四维是否全空。
//
// 下发给客户端时全空要出 null：客户端对缺失 / null / {} 三种都是空列表，
// 但 null 能让"这个分类没配筛选"这件事在响应里一眼可见。
func (e CategoryExtend) Empty() bool {
	return len(e.Area) == 0 && len(e.Year) == 0 && len(e.Class) == 0 && len(e.Lang) == 0
}

// Merge 用 other 里非空的维度覆盖自身，返回合并结果。
//
// 语义：配置优先，没配的维度保留原来的值（调用方传入的库内真实分布）。
// 某个维度配置成空串或空数组时按"没配"处理，继续用真实分布——
// 后台四个输入框留空是常态，不该因此让整行消失。
func (e CategoryExtend) Merge(other CategoryExtend) CategoryExtend {
	out := e
	if len(other.Area) > 0 {
		out.Area = other.Area
	}
	if len(other.Year) > 0 {
		out.Year = other.Year
	}
	if len(other.Class) > 0 {
		out.Class = other.Class
	}
	if len(other.Lang) > 0 {
		out.Lang = other.Lang
	}
	return out
}

const (
	// extendMaxValues 是单维候选值上限。苹果CMS 后台一维通常 5–10 个，
	// 20 是给"年份"这类会持续累积的维度留的余量；再多筛选条也滚不动。
	extendMaxValues = 20
	// extendMaxValueLen 是单个候选值长度上限，与 vod 表 area/year/lang/class 的列宽对齐。
	extendMaxValueLen = 32
	// extendTrimCutset 是逗号串的分隔符集合：旧数据里中英文逗号、分号、竖线都出现过。
	extendTrimCutset = ",，;；|"
)

// ParseCategoryExtend 解析 category.extend_filter。
//
// 容错优先——这一列是历史数据与手填数据的混合，任何形态都不能让分类接口失败：
//   - 空串 / "null" / 非法 JSON：四维全空（调用方回退到真实分布）
//   - 值是逗号串（旧 macCMS 全是这种）或字符串数组（新后台写入的形态）
//   - 年份可能是 JSON 数字（2025 而不是 "2025"），按字符串收
//
// 键缺失与值为空都返回 nil，两者在下发时等价：该维度没有配置。
func ParseCategoryExtend(raw string) CategoryExtend {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return CategoryExtend{}
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &fields); err != nil {
		return CategoryExtend{}
	}
	return CategoryExtend{
		Area:  parseExtendValues(fields, "area"),
		Year:  parseExtendValues(fields, "year"),
		Class: parseExtendValues(fields, "class"),
		Lang:  parseExtendValues(fields, "lang"),
	}
}

// parseExtendValues 取一个维度的候选值；键不存在返回 nil。
func parseExtendValues(fields map[string]json.RawMessage, key string) []string {
	raw, ok := fields[key]
	if !ok {
		return nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		// 不是数组：按标量读（旧数据里值是逗号串，年份常写成数字）。
		return cleanExtendValues(splitExtendValues(scalarExtendValue(raw)))
	}
	return cleanExtendValues(list)
}

// scalarExtendValue 把一个标量值读成字符串。
//
// 形态不认识时返回空串，调用方按"没配"处理——历史脏数据猜不得，
// 猜错会在筛选页多出一个谁也没配过的选项。
func scalarExtendValue(raw json.RawMessage) string {
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		return single
	}
	var num json.Number
	if err := json.Unmarshal(raw, &num); err == nil {
		return num.String()
	}
	return ""
}

// splitExtendValues 按分隔符拆开，保留原始顺序。
func splitExtendValues(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool {
		return strings.ContainsRune(extendTrimCutset, r)
	})
}

// cleanExtendValues 去空白、去空项、去重（首次出现的位置为准），并截断数量与长度。
func cleanExtendValues(values []string) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		if len([]rune(value)) > extendMaxValueLen {
			continue
		}
		seen[value] = true
		out = append(out, value)
		if len(out) >= extendMaxValues {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// EncodeCategoryExtend 把四维候选值写成 category.extend_filter。
//
// 只写有值的维度；全空返回空串，调用方据此把列存成 NULL（= 没配）。
// 值与值之间用英文逗号——与旧 macCMS 的 type_extend 一致，两边数据可以互换。
func EncodeCategoryExtend(e CategoryExtend) string {
	fields := make(map[string]string, 4)
	put := func(key string, values []string) {
		cleaned := cleanExtendValues(values)
		if len(cleaned) == 0 {
			return
		}
		fields[key] = strings.Join(cleaned, ",")
	}
	put("area", e.Area)
	put("year", e.Year)
	put("class", e.Class)
	put("lang", e.Lang)
	if len(fields) == 0 {
		return ""
	}
	raw, err := json.Marshal(fields)
	if err != nil {
		// map[string]string 的 Marshal 不会失败；真失败也只是没有筛选词，
		// 不值得让整个后台保存报错。
		return ""
	}
	return string(raw)
}
