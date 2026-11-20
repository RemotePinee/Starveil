// Package vodpage 渲染影片详情页（服务端 HTML，供搜索引擎与分享抓取）。
//
// 与 /play/ 的分工：详情页只放元信息、海报、线路与选集链接，不直接播放；
// 播放仍走 /play/{vod}/{sid}/{nid}，付费墙判定在那里统一处理。
package vodpage

import (
	"html/template"
	"io"
)

// Page 是详情页模型。
type Page struct {
	SiteName    string
	Canonical   string
	OgImage     string
	Title       string
	Description string
	Vod         Vod
	Lines       []Line
	PlayHref    string
}

// Vod 是页面展示所需的影片字段（不直接暴露领域模型，避免模板依赖仓储字段）。
type Vod struct {
	ID       int
	Name     string
	Poster   string
	Year     string
	Area     string
	Score    string
	Remarks  string
	Blurb    string
	Category string
}

// Line 是一条播放线路及其选集。
type Line struct {
	Name     string
	Episodes []Episode
}

// Episode 是选集链接；Locked 只影响文案，不影响链接。
type Episode struct {
	Label  string
	Href   string
	Locked bool
}

// Render 输出完整 HTML。
func Render(w io.Writer, page Page) error {
	return detailTemplate.Execute(w, page)
}

var detailTemplate = template.Must(template.New("vod").Parse(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{{.Title}}</title>
<meta name="description" content="{{.Description}}">
<link rel="canonical" href="{{.Canonical}}">
<meta property="og:type" content="video.tv_show">
<meta property="og:site_name" content="{{.SiteName}}">
<meta property="og:title" content="{{.Title}}">
<meta property="og:description" content="{{.Description}}">
<meta property="og:url" content="{{.Canonical}}">
{{if .OgImage}}<meta property="og:image" content="{{.OgImage}}">{{end}}
<meta name="twitter:card" content="summary_large_image">
<style>
:root{color-scheme:dark}
*{box-sizing:border-box}
body{margin:0;background:#252525;color:#e9e9ee;font:16px/1.6 -apple-system,BlinkMacSystemFont,"Segoe UI","Noto Sans SC",sans-serif}
a{color:#25cee8;text-decoration:none}
a:hover{text-decoration:underline}
.wrap{max-width:1120px;margin:0 auto;padding:24px 16px 64px}
.top{display:flex;align-items:center;gap:16px;padding:16px 0 24px}
.brand{font-weight:700;letter-spacing:.08em}
.hero{display:flex;gap:24px;align-items:flex-start}
.poster{width:220px;aspect-ratio:2/3;object-fit:cover;border-radius:12px;background:#2c2c2c;flex:none}
.meta h1{margin:0 0 8px;font-size:28px;line-height:1.25}
.tags{display:flex;flex-wrap:wrap;gap:8px;margin:0 0 12px;padding:0;list-style:none;color:#b9bac2;font-size:14px}
.tags li{background:#2c2c2c;border-radius:999px;padding:2px 10px}
.blurb{color:#b9bac2;margin:0 0 18px;white-space:pre-wrap}
.play{display:inline-block;background:#25cee8;color:#101418;font-weight:700;border-radius:12px;padding:10px 22px}
.section{margin-top:28px}
.section h2{font-size:18px;margin:0 0 12px}
.episodes{display:flex;flex-wrap:wrap;gap:8px}
.episodes a{background:#2c2c2c;border-radius:8px;padding:8px 14px;font-size:14px}
.episodes a[data-locked="true"]{color:#9a9ba4}
.foot{margin-top:48px;color:#9a9ba4;font-size:13px;border-top:1px solid #363636;padding-top:16px}
@media(max-width:640px){.hero{flex-direction:column}.poster{width:150px}.meta h1{font-size:22px}}
</style>
</head>
<body>
<div class="wrap">
  <header class="top"><a class="brand" href="/">{{.SiteName}}</a></header>
  <main class="hero">
    {{if .Vod.Poster}}<img class="poster" src="{{.Vod.Poster}}" alt="{{.Vod.Name}} 海报" loading="eager">{{end}}
    <div class="meta">
      <h1>{{.Vod.Name}}</h1>
      <ul class="tags">
        {{if .Vod.Category}}<li>{{.Vod.Category}}</li>{{end}}
        {{if .Vod.Year}}<li>{{.Vod.Year}}</li>{{end}}
        {{if .Vod.Area}}<li>{{.Vod.Area}}</li>{{end}}
        {{if .Vod.Score}}<li>评分 {{.Vod.Score}}</li>{{end}}
        {{if .Vod.Remarks}}<li>{{.Vod.Remarks}}</li>{{end}}
      </ul>
      <p class="blurb">{{.Description}}</p>
      {{if .PlayHref}}<a class="play" href="{{.PlayHref}}">立即播放</a>{{end}}
    </div>
  </main>
  {{range .Lines}}
  <section class="section">
    <h2>{{.Name}}</h2>
    <div class="episodes">
      {{range .Episodes}}<a href="{{.Href}}" data-locked="{{if .Locked}}true{{else}}false{{end}}">{{.Label}}</a>{{end}}
    </div>
  </section>
  {{end}}
  <footer class="foot">本站内容来自公开采集，仅供演示与学习使用。</footer>
</div>
</body>
</html>
`))
