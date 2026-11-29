// Package playpage 渲染 Web 播放页。
//
// 这一层只做"把数据摆进模板"，判定全部在上游（`vod.Source.PlayKind`）：
// 页面不该重新解释 need_parse / 扩展名，否则同一条线路在 App 与 Web 上会有两种结论。
//
// 与苹果CMS 的关系：`parse` 类线路就是把解析站整页 iframe 进来（见 static/player/parse.js），
// 解析站在自己的 origin 里渲染播放器——浏览器端不需要 CORS 代理，也不需要嗅探。
package playpage

import (
	"embed"
	"html/template"
	"io"
)

//go:embed template/play.html
var templateFS embed.FS

//go:embed assets
var Assets embed.FS

// Page 是播放页需要的全部数据。
type Page struct {
	VodID       int
	VodName     string
	EpisodeName string
	// Skin 是后台 app_theme_ui 归一后的 0-5；模板只用它挂预定义的 CSS 类，
	// 避免把配置原样写进 style 属性（播放页 CSP 不允许内联样式）。
	Skin string
	// Lines 是线路切换（sid 1 起，与 App 的 sid 一致）。
	Lines []Line
	// Episodes 是当前线路的选集。
	Episodes []Episode
	// Kind 与 vod.PlayKind 同值：direct / parse / page / external。
	Kind string
	// MediaURL 仅 direct 用：直接喂给 <video>/hls.js 的地址。
	MediaURL string
	// EmbedURL 仅 parse/page 用：iframe 的 src。
	EmbedURL string
	// OpenExternal 是"新窗口打开"地址：解析站拒绝被嵌入时用户仍有出口。
	OpenExternal string
	// WatchHref 指向站内播放页 /watch/{vod}/{sid}/{nid}：带登录态、试看、
	// 单集解锁、弹幕与评论。分享页本身是匿名的，只负责把用户送过去。
	WatchHref string
	// Notice 是页面上的一条提示（锁着、解析地址缺失等），空串不渲染。
	Notice string
	// Tip 是播放器配置里的运营提示。
	Tip string
}

// Line 是一条线路的切换入口。
type Line struct {
	Label  string
	Href   string
	Active bool
}

// Episode 是选集里的一集；Href 指向本线路这一集的播放页。
type Episode struct {
	NID    int
	Name   string
	Href   string
	Active bool
	Locked bool
}

var tmpl = template.Must(template.ParseFS(templateFS, "template/play.html")) //nolint:gochecknoglobals // 编译期模板，只读

// Render 输出整页 HTML。
func Render(w io.Writer, p Page) error {
	return tmpl.Execute(w, p)
}
