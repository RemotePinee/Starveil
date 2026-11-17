// Package vod 是内容域的纯逻辑：模型、筛选规则、排序白名单。
//
// 这一层不 import database/sql、net/http、time.Now：时间从参数进，
// 排序只接受白名单值，**SQL 片段永远不来自用户输入**。
package vod

import (
	"strings"
)

// 分页与关键词边界（与客户端一致：limit 默认 20）。
const (
	DefaultLimit = 20
	MaxLimit     = 60
	MaxKeyword   = 64
)

// Order 是排序方式。领域层只表达语义，不产出 SQL：
// 具体列名与方向（含表别名）由 repo 层映射，避免领域模型耦合表结构。
type Order string

const (
	// OrderNewest 最近更新优先（默认）。
	OrderNewest Order = "newest"
	// OrderHits 播放量优先。
	OrderHits Order = "hits"
	// OrderScore 评分优先。
	OrderScore Order = "score"
)

// Valid 判断是否为已知排序值，未知值一律按默认处理。
func (o Order) Valid() bool {
	switch o {
	case OrderNewest, OrderHits, OrderScore:
		return true
	default:
		return false
	}
}

// Item 是列表里的影片。
type Item struct {
	ID         int
	Name       string
	Poster     string
	Remarks    string
	Year       string
	Area       string
	Score      string
	Blurb      string
	CategoryID int
	Category   string
	ParentName string
}

// Episode 是单集。
type Episode struct {
	SourceIndex int
	Number      int
	Title       string
	URL         string
}

// Source 是同一条播放源下的全部剧集（对应客户端 sid / from / urls）。
// Source 是一条播放线路。
//
// From 是 vod_play_from 里的标签（heem/ncat/youku…），也是 vod_episode.source_name
// 的值；Show/NeedParse/ParseURL/Tip 来自 vodplayer 表里 code 相同的那一项。
// 配置缺失时 Show 为空，由客户端回落显示 From——不能在这里兜底成「线路N」，
// 那会把「这条线路没有播放器配置」这个事实藏起来。
type Source struct {
	Index     int
	From      string
	Show      string
	NeedParse int
	ParseURL  string
	Tip       string
	Episodes  []Episode
}

// Detail 是详情页需要的全部字段。
type Detail struct {
	Item
	Sources []Source
	Related []Item
}

// Category 是分类树节点。
type Category struct {
	ID       int
	ParentID int
	Name     string
	Sort     int
}

// Filter 是列表查询条件。
//
// 零值即"不限"，但 Page/Limit 会被 Normalized 修正。
type Filter struct {
	CategoryID int
	// TypeIDs 是"多个父分类的并集"（客户端分类页一级选「全部」时下发）。
	TypeIDs []int
	Keyword string
	Area    string
	Year    string
	Lang    string
	Class   string
	Order   Order
	Page    int
	Limit   int
}

// Normalized 修正越界值并裁掉非法字符。
//
// 规则来自客户端契约：page 从 1 起、limit 夹在 1..60、关键词限长。
// 这里不做"报错"：历史接口对越界值是静默夹取，客户端依赖这个行为。
func (f Filter) Normalized() Filter {
	out := f

	out.Page = maxInt(out.Page, 1)
	switch {
	case out.Limit <= 0:
		out.Limit = DefaultLimit
	case out.Limit > MaxLimit:
		out.Limit = MaxLimit
	}

	out.Keyword = strings.TrimSpace(out.Keyword)
	if len(out.Keyword) > MaxKeyword {
		out.Keyword = out.Keyword[:MaxKeyword]
	}
	out.Area = strings.TrimSpace(out.Area)
	out.Year = strings.TrimSpace(out.Year)
	out.Lang = strings.TrimSpace(out.Lang)
	out.Class = strings.TrimSpace(out.Class)

	// 去重并丢掉非正数，避免 `IN ()` 或负数噪音。
	out.TypeIDs = positiveUnique(f.TypeIDs)
	return out
}

// Offset 是 SQL OFFSET。
func (f Filter) Offset() int { return (f.Page - 1) * f.Limit }

func positiveUnique(in []int) []int {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[int]struct{}, len(in))
	out := make([]int, 0, len(in))
	for _, v := range in {
		if v <= 0 {
			continue
		}
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
