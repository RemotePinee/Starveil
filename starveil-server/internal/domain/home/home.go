// Package home 是首页运营域的纯逻辑：轮播、专区、快捷入口、卡片位。
//
// 这一层不 import database/sql、net/http：
// - 数据从 repo 以模型形式传入；
// - 排序、过滤、降级规则写在这里，便于单测；
// - 对外只暴露语义（Slot、Banner…），不暴露表名或列名。
package home

import "github.com/RemotePinee/starveil-server/internal/domain/vod"

// Slot 是首页固定卡片位。
//
// 与旧插件的 cuican_block.position 一一对应，但用枚举收口：
// 旧库允许写任意字符串，拼错时后台静默不显示；这里写错在编译期就报错。
type Slot string

const (
	// SlotHome 首页普通专区（v1.main/category）。
	SlotHome Slot = "home"
	// SlotFeatured 编辑精选（v1.main/featured）。
	SlotFeatured Slot = "featured"
	// SlotHot 热度榜（v1.main/hot）。
	SlotHot Slot = "hot"
	// SlotGuess 猜你喜欢（v1.main/guess）。
	SlotGuess Slot = "guess"
	// SlotTrailer 新片预告（v1.main/trailer）。
	//
	// 只有 Web 用：客户端没有这个模块，home_modules 里的 trailer 会在
	// Kotlin 的 HomeModule 映射层被丢弃。这个 slot 只存标题/副标题/状态，
	// 影片由 setting.trailer_type_id 指向的分类决定，不落 vod_ids。
	SlotTrailer Slot = "trailer"
)

// Valid 判断是否为已知卡片位。
func (s Slot) Valid() bool {
	switch s {
	case SlotHome, SlotFeatured, SlotHot, SlotGuess, SlotTrailer:
		return true
	default:
		return false
	}
}

// DefaultTitle 返回卡片位的兜底标题：运营没填时客户端显示它。
func (s Slot) DefaultTitle() string {
	switch s {
	case SlotFeatured:
		return "编辑精选"
	case SlotHot:
		return "热度榜"
	case SlotGuess:
		return "猜你喜欢"
	case SlotTrailer:
		return "新片预告"
	case SlotHome:
		return "推荐"
	default:
		return ""
	}
}

// Banner 是首页轮播图。
type Banner struct {
	ID       int
	Title    string
	Subtitle string
	Pic      string
	// VodID 非 0 时客户端点击跳详情；否则跳 URL。
	VodID int
	URL   string
	Style string
}

// Block 是首页专区（一组有序影片）。
type Block struct {
	ID         int
	Title      string
	Subtitle   string
	Layout     string
	CategoryID int
	Vods       []vod.Item
}

// Link 是搜索栏下方的快捷入口。
type Link struct {
	Title      string
	Subtitle   string
	Bg         string
	TargetType string
	TargetID   int
	URL        string
}

// Spotlight 是固定卡片位（精选/热榜/猜你喜欢）的载荷。
type Spotlight struct {
	Title    string
	Subtitle string
	Vods     []vod.Item
}

// Startup 是启动配置：旧插件把 128 个键原样下发给客户端。
//
// 这里保留 map 形态而不是逐字段建结构体：键由运营后台维护、会随版本增减，
// 逐字段映射会让"新增一个配置项"变成一次发版。
type Startup struct {
	Settings map[string]string
}

// CategoryNode 是分类树的一个节点：id + 父级 + 名字。
//
// 放在领域层而不是 repo：启动配置要拼「短剧分类 / 顶部 tab / 分类树」三份数据，
// service 直接依赖 repo 的 mysql 类型会破坏分层。
type CategoryNode struct {
	ID       int
	ParentID int
	Name     string
}
