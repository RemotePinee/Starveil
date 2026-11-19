package vod

import (
	"encoding/json"
	"strings"
)

/*
	多值字段（area / year / class / lang）的规范化。

	源站的 vod_area 不是单值：`中国大陆,美国`、`瑞典,西班牙` 这类合拍片很常见，
	苹果CMS 把它们原样存在一列里，筛选靠 LIKE 模糊匹配。新后端要精确匹配，
	否则「中国大陆,美国」这类行永远筛不出来；直接按逗号拆又会让筛选谓词
	和存储格式纠缠在一起（LIKE '%美国%' 会把「美国」误命中「美国队长」）。

	所以每个多值字段带一份规范化副本（vod.area_list 等，JSON 数组文本）：
	写入时拆开，筛选走 JSON_CONTAINS，聚合走 JSON_TABLE。
	这一层只做「拆」与「编码」，哪些列算多值由调用方决定。
*/

// valueSeparators 是源站多值串的分隔符。英文逗号是 macCMS 的标准写法，
// 中文逗号/分号/竖线在采集来的历史数据里都出现过。
const valueSeparators = ",，;；|"

// valueMaxLen 是单个取值的长度上限，与 vod.area/year/lang/class 的列宽（32）对齐：
// 超长的既不像真实地区，也会把筛选条撑坏。
const valueMaxLen = 32

// SplitValues 把源站的多值串拆成元素：去空白、去空项、去重，保留首次出现顺序。
//
// 返回 nil 而不是空切片：调用方靠 nil 判定「这个字段没有值」，
// 写库时落 NULL，与空数组区分开。
func SplitValues(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return strings.ContainsRune(valueSeparators, r)
	})
	out := make([]string, 0, len(parts))
	seen := make(map[string]bool, len(parts))
	for _, part := range parts {
		value := strings.TrimSpace(part)
		if value == "" || seen[value] || len([]rune(value)) > valueMaxLen {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// EncodeValueList 把元素编码成 JSON 数组文本（`["中国大陆","美国"]`）。
//
// 空输入返回空串，调用方据此写 NULL：列是 NULL 表示「这部片没有这个维度」，
// 与「值是空数组」在 JSON_CONTAINS 下结果不同（NULL 不参与匹配），不能混。
func EncodeValueList(values []string) string {
	if len(values) == 0 {
		return ""
	}
	raw, err := json.Marshal(values)
	if err != nil {
		// []string 的 Marshal 不会失败；真失败也只是少一个筛选维度，
		// 不值得让整条采集入库失败。
		return ""
	}
	return string(raw)
}

// ValueList 是写入路径的唯一入口：源站原文进，可直接塞给 SQL 参数出。
// 没有值时返回 nil（落 NULL），不是空串。
func ValueList(raw string) any {
	if enc := EncodeValueList(SplitValues(raw)); enc != "" {
		return enc
	}
	return nil
}
