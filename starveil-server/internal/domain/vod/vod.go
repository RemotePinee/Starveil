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
	Backdrop   string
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
//
// Locked 是**请求态**而不是内容态：同一条记录对会员是 false、对游客是 true，
// 由详情页按付费墙判定后填。URL 被付费墙清空时，Locked 是唯一还能告诉
// 客户端"这里有一集、只是没给你地址"的信号。
type Episode struct {
	SourceIndex int
	Number      int
	Title       string
	URL         string
	Locked      bool
}

// Source 是同一条播放源下的全部剧集（对应客户端 sid / from / urls）。
// Source 是一条播放线路。
//
// From 是 vod_play_from 里的标签（heem/ncat/youku…），也是 vod_episode.source_name
// 的值；Show/NeedParse/ParseURL/Tip 来自 vodplayer 表里 code 相同的那一项。
// 配置缺失时 Show 为空，由客户端回落显示 From——不能在这里兜底成「线路N」，
// 那会把「这条线路没有播放器配置」这个事实藏起来。
type Source struct {
	Index int
	From  string
	Show  string
	// HasPlayer 表示 vodplayer 表里有这条线路的配置。
	//
	// 必须在 NeedParse 之外单独给：ps=0 与"整条线路没有配置"在下发值上都是 0，
	// 客户端分不清就会沿用老的"按 URL 正则猜要不要解析"，于是运营在后台关掉解析也不生效。
	HasPlayer bool
	NeedParse int
	// ParseURL 是**网页型**解析站（构造成 iframe / WebView 的地址）；
	// ParseJSONURL 是**返回 JSON** 的解析接口（App 用 HTTP 直取）。
	// 两者可同时配置：Web 端优先用 ParseURL，App 优先用 ParseJSONURL。
	ParseURL     string
	ParseJSONURL string
	// Target 是播放器的打开方式（苹果CMS 的 `_self` / `_blank`）。
	// Web 端在被解析站拒绝嵌入（X-Frame-Options）时按它改在新窗口打开；
	// App 不读这个字段，它有自己的播放层。
	Target string
	Tip    string
	// EpisodeCount / BrokenCount 是这条线路在库里的总集数与不可播集数。
	//
	// 详情页用它提示「24 集 / 2 集失效」，播放端据此优先选完整线路；
	// 退役线没有剧集，两个值都是 0。
	EpisodeCount int
	BrokenCount  int
	Episodes     []Episode
}

// Detail 是详情页需要的全部字段。
type Detail struct {
	Item
	// BannerPic 是 banner 表里按 vod_id 匹配到的启用中幻灯片图；为空表示未配置。
	BannerPic string
	Sources   []Source
	Related   []Item
}

// Category 是分类树节点。
type Category struct {
	ID       int
	ParentID int
	Name     string
	Sort     int
	// ExtendFilter 是 category.extend_filter 的原文（旧 macCMS 的 type_extend JSON），
	// 解析在 service 层：repo 只负责原样搬运，不为历史脏数据背锅。
	ExtendFilter string
	// Extend 是合并后的四维候选值：配置优先，没配的维度回退到库内真实分布。
	Extend CategoryExtend
}

// ExpandCategories 把一个分类 id 展开成「它自己 + 所有后代」的 id 集合。
//
// 分类是树：运营把采集绑定到「河马·甜宠言情」，客户端点父分类「河马」时
// 必须能看到这些片子。只按 category_id = 父id 精确匹配，父分类永远是空的。
//
// 苹果CMS 同样是这个语义（type_id 会带上 type_pid 的子分类）。
// 返回 nil 表示这个 id 不存在于树里，调用方按原值精确匹配。
func ExpandCategories(all []Category, rootID int) []int {
	if rootID <= 0 {
		return nil
	}
	children := make(map[int][]int, len(all))
	exists := make(map[int]bool, len(all))
	for _, c := range all {
		exists[c.ID] = true
		if c.ParentID > 0 {
			children[c.ParentID] = append(children[c.ParentID], c.ID)
		}
	}
	if !exists[rootID] {
		return nil
	}
	// 广度优先：分类树只有两三层，不需要递归也不需要防环的复杂度
	out := []int{rootID}
	seen := map[int]bool{rootID: true}
	for i := 0; i < len(out); i++ {
		for _, child := range children[out[i]] {
			if seen[child] {
				continue
			}
			seen[child] = true
			out = append(out, child)
		}
	}
	return out
}

// Filter 是列表查询条件。
//
// 零值即"不限"，但 Page/Limit 会被 Normalized 修正。
type Filter struct {
	CategoryID int
	// TypeIDs 是"多个父分类的并集"（客户端分类页一级选「全部」时下发）。
	TypeIDs []int
	// ExcludeCategoryIDs 是「这些分类的影片一律不返回」。
	//
	// 存在的唯一理由是新片预告：预告片采集进来也只是给首页模块用的素材，
	// 不该出现在片库列表、搜索和筛选结果里。调用方要显式看预告分类时
	// 不传它（见 handlers/vod.go 的 list），两者同时传会得到空结果。
	ExcludeCategoryIDs []int
	Keyword            string
	Area               string
	Year               string
	Lang               string
	Class              string
	Order              Order
	Page               int
	Limit              int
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
	out.ExcludeCategoryIDs = positiveUnique(f.ExcludeCategoryIDs)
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
