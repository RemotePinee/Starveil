package collect

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

/*
 * 苹果CMS JSON 响应解析。
 *
 * 外壳形如：
 *   { "code":1, "msg":"数据列表", "page":1, "pagecount":100,
 *     "limit":"20", "total":1000,
 *     "list":[{"vod_id":1,"vod_name":"...","type_id":1,...}],
 *     "class":[{"type_id":1,"type_pid":0,"type_name":"电影"}] }
 *
 * 两个坑：
 * 1. page / pagecount / limit / total 在不同版本里可能是数字也可能是字符串
 *    （Provide.php 里 limit 直接取自 config，通常是 "20" 这种字符串）。
 *    所以这几个字段统一用 flexInt 收，不要直接声明成 int。
 * 2. class **只在 ac=list 时出现**，ac=videolist/detail 时没有这个键。
 */

// flexInt 兼容 JSON 里的数字与数字字符串。
type flexInt int

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := string(bytes.Trim(b, `"`))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		// 解析不出来就当 0：分页元数据不完整不该让整页采集失败
		*f = 0
		return nil
	}
	*f = flexInt(n)
	return nil
}

// flexString 接受 JSON 里的字符串或数字，统一存成字符串。
//
// 同一个字段在各家源站上的类型不一样：vod_score 有的给 "0.0"，有的给 0.0。
// 用 string 接数字、用 float64 接字符串，都会让整个响应解析失败。
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	s = strings.Trim(s, `"`)
	if s == "null" {
		s = ""
	}
	*f = flexString(s)
	return nil
}

type sourceJSON struct {
	Code      int          `json:"code"`
	Msg       string       `json:"msg"`
	Page      flexInt      `json:"page"`
	PageCount flexInt      `json:"pagecount"`
	Limit     flexInt      `json:"limit"`
	Total     flexInt      `json:"total"`
	List      []SourceItem `json:"list"`
	Class     []SourceType `json:"class"`
}

func parseJSON(body []byte) ([]SourceItem, SourcePage, []SourceType, error) {
	var out sourceJSON
	if err := json.Unmarshal(body, &out); err != nil {
		// 把响应的开头带出去：403 HTML、CDN 拦截页都靠这段定位
		return nil, SourcePage{}, nil, fmt.Errorf(
			"collect: JSON 解析失败：%w；响应开头：%.60s", err, snippet(body))
	}
	if out.Code != 1 {
		return nil, SourcePage{}, nil, fmt.Errorf(
			"collect: 源站返回 code=%d msg=%q", out.Code, out.Msg)
	}
	pg := SourcePage{
		Page:        int(out.Page),
		PageCount:   int(out.PageCount),
		PageSize:    int(out.Limit),
		RecordCount: int(out.Total),
	}
	return out.List, pg, normalizeTypes(out.Class), nil
}

// normalizeTypes 去掉 id 或名字为空的分类，并把 pid 归一到 "0"。
// 绑定页拿它直接渲染，脏数据不该漏到界面上。
func normalizeTypes(in []SourceType) []SourceType {
	out := make([]SourceType, 0, len(in))
	for _, t := range in {
		// ID 是 flexInt，解析不出来当 0——0 不是合法的分类 id，丢掉
		if t.ID == 0 || t.Name == "" {
			continue
		}
		out = append(out, t)
	}
	return out
}

// snippet 取响应开头用于报错，最多 200 字节。
func snippet(b []byte) string {
	const maxLen = 200
	if len(b) > maxLen {
		b = b[:maxLen]
	}
	return string(bytes.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		return r
	}, b))
}
