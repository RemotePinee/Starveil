// Package vodpage 渲染影片详情页（服务端 HTML，供搜索引擎与分享抓取）。
//
// 与 /play/ 的分工：详情页只放元信息、海报、线路与选集链接，不直接播放；
// 播放仍走 /play/{vod}/{sid}/{nid}，付费墙判定在那里统一处理。
package vodpage

import (
	"encoding/json"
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
	// Accent 默认固定为极简纯白 #ffffff，不再跟随后台 app_theme_ui。
	Accent   string
	Vod      Vod
	Lines    []Line
	PlayHref string
	JSONLD   template.JS
}

// Vod 是页面展示所需的影片字段（不直接暴露领域模型，避免模板依赖仓储字段）。
type Vod struct {
	ID        int
	Name      string
	Poster    string
	HeroImage string
	Year      string
	Area      string
	Score     string
	Remarks   string
	Blurb     string
	Category  string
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
	if page.Accent == "" {
		page.Accent = "#ffffff"
	}
	if page.JSONLD == "" {
		page.JSONLD = buildJSONLD(page)
	}
	return detailTemplate.Execute(w, page)
}

func buildJSONLD(page Page) template.JS {
	schemaType := "Movie"
	for _, line := range page.Lines {
		if len(line.Episodes) > 1 {
			schemaType = "TVSeries"
			break
		}
	}
	payload := map[string]any{
		"@context":    "https://schema.org",
		"@type":       schemaType,
		"name":        page.Vod.Name,
		"description": page.Description,
		"url":         page.Canonical,
	}
	if page.OgImage != "" {
		payload["image"] = page.OgImage
	}
	if page.Vod.Year != "" {
		payload["datePublished"] = page.Vod.Year
	}
	if page.Vod.Category != "" {
		payload["genre"] = page.Vod.Category
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	return template.JS(raw) //nolint:gosec // encoding/json 自动转义 < > &，仅用于 application/ld+json 数据块
}

//nolint:gochecknoglobals // 编译期模板，只读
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
{{if .JSONLD}}<script type="application/ld+json">{{.JSONLD}}</script>{{end}}
<style>
:root{color-scheme:dark;--accent:{{.Accent}};--bg:#111319;--surface:#1a1d22;--raised:#22262d;--line:#2b3038;--fg:#f4f5f6;--fg2:#a4a9b0;--fg3:#6f747c}
*{box-sizing:border-box}
html,body{margin:0;background:var(--bg);color:var(--fg);font:14px/1.5 "Inter","Noto Sans SC","PingFang SC","Microsoft YaHei",sans-serif;-webkit-font-smoothing:antialiased}
a{color:inherit;text-decoration:none}
a:focus-visible,button:focus-visible{outline:2px solid var(--accent);outline-offset:3px}
img{display:block}
.sf-head{position:fixed;inset:0 0 auto;z-index:999;height:76px;padding:0 60px;background:rgba(10,12,16,.88);backdrop-filter:blur(15px) saturate(120%)}
.sf-head-inner{display:flex;align-items:center;width:100%;height:76px}
.sf-logo{display:inline-flex;align-items:center;gap:8px;color:#f4f5f6;font-size:22px;font-weight:800;letter-spacing:-.02em}
.sf-logo-dot{width:6px;height:6px;border-radius:50%;background:var(--accent)}
.sf-nav{display:flex;align-items:center;height:100%;margin-left:54px}
.sf-nav a{display:flex;align-items:center;height:100%;margin-right:36px;color:rgba(244,245,246,.87);font-size:14px;transition:color .25s}
.sf-nav a:hover{color:#fff}
.sf-actions{display:flex;align-items:center;gap:26px;margin-left:auto;color:rgba(244,245,246,.87)}
.sf-icon{display:grid;width:24px;height:44px;place-items:center}
.sf-icon:hover{color:#fff}
.sf-mobile{display:none;position:relative;margin-right:10px}
.sf-mobile summary{display:grid;width:32px;height:40px;place-items:center;list-style:none;cursor:pointer;color:var(--fg)}
.sf-mobile summary::-webkit-details-marker{display:none}
.sf-mobile-panel{position:fixed;top:64px;left:0;right:0;display:flex;flex-direction:column;gap:2px;padding:14px 16px 20px;background:rgba(12,14,18,.98);backdrop-filter:blur(18px);box-shadow:0 20px 40px rgba(0,0,0,.45)}
.sf-mobile-panel a{padding:12px 4px;color:var(--fg);font-size:16px}

.sf-page{max-width:1808px;width:calc(100% - 120px);margin:0 auto}
.hero{position:relative;isolation:isolate;overflow:hidden;min-height:680px;padding:150px 0 56px;display:flex;align-items:flex-end}
.hero-bg{position:absolute;inset:0;z-index:-2;width:100%;height:100%;object-fit:cover;object-position:center 22%;opacity:.72}
.hero-fallback{position:absolute;inset:0;z-index:-2;background:radial-gradient(ellipse at 76% 16%,color-mix(in srgb,var(--accent) 18%,transparent),transparent 52%),linear-gradient(145deg,#1d2026,var(--bg) 76%)}
.hero-shade{position:absolute;inset:0;z-index:-1;background:linear-gradient(to top,var(--bg) 2%,rgba(17,19,25,.78) 32%,rgba(17,19,25,.22) 72%,rgba(17,19,25,.48) 100%),linear-gradient(to right,rgba(17,19,25,.86),rgba(17,19,25,.24) 48%,transparent 76%)}
.copy{max-width:640px}
.kicker{margin:0;color:var(--accent);font-size:12px;font-weight:600;letter-spacing:.14em;text-transform:uppercase}
h1{margin:14px 0 0;font-size:40px;font-weight:700;line-height:1.15;letter-spacing:-.03em}
.tags{display:flex;flex-wrap:wrap;gap:8px;margin:16px 0 0;padding:0;list-style:none;color:var(--fg2);font-size:13px}
.tags li{padding:3px 10px;border-radius:6px;background:rgba(255,255,255,.08)}
.tags .score{color:var(--accent);font-weight:600}
.blurb{max-width:620px;margin:16px 0 0;color:var(--fg2);font-size:13px;line-height:1.65;display:-webkit-box;-webkit-line-clamp:4;-webkit-box-orient:vertical;overflow:hidden;white-space:pre-wrap}
.actions{display:flex;flex-wrap:wrap;gap:8px;margin-top:24px}
.play{display:inline-flex;height:40px;align-items:center;justify-content:center;padding:0 26px;border-radius:999px;background:#fff;color:#111319;font-weight:700;font-size:14px}
.play:hover{opacity:.88}
.ghost{display:inline-flex;height:40px;align-items:center;justify-content:center;padding:0 22px;border-radius:999px;background:rgba(255,255,255,.16);color:#fff;font-size:14px;font-weight:600}
.section{padding-top:52px}
.section-head{display:flex;align-items:baseline;justify-content:space-between;gap:16px;margin-bottom:18px}
h2{margin:0;font-size:22px;font-weight:700;line-height:32px}
.count{font-size:13px;color:var(--fg3)}
.episode-scroll{max-height:212px;overflow-y:auto;padding-right:8px;scrollbar-width:thin;scrollbar-color:#3a4048 transparent}
.episodes{display:flex;flex-wrap:wrap;gap:8px}
.episodes a{display:inline-flex;min-height:40px;align-items:center;justify-content:center;padding:0 16px;border-radius:6px;background:var(--raised);color:rgba(244,245,246,.87);font-size:13px;transition:background .2s,color .2s}
.episodes a:hover{background:#2c313a;color:#fff}
.episodes a[data-locked="true"]{color:#d8b26a}
.foot{margin-top:64px;padding:28px 0 36px;background:#0c0e12;color:var(--fg3);font-size:12px}
.foot-inner{display:flex;flex-wrap:wrap;justify-content:space-between;gap:12px}
.foot a{color:var(--fg2)}
@media(max-width:991px){
 .sf-head{padding:0 24px;height:68px}.sf-head-inner{height:68px}.sf-nav{display:none}.sf-mobile{display:block}.sf-mobile-panel{top:68px}
 .hero{min-height:560px;padding:120px 0 40px}
 h1{font-size:32px}
}
@media(max-width:767px){
 .sf-head{padding:0 16px;height:64px}.sf-mobile-panel{top:64px}.sf-head-inner{height:64px}.sf-logo{font-size:18px}.sf-actions{gap:14px}
 .sf-page{width:calc(100% - 32px)}
 .hero{min-height:520px;padding:100px 0 32px}
 .hero-bg{opacity:.58}
 h1{font-size:28px}
 .copy{max-width:100%}
 .blurb{-webkit-line-clamp:3}
 .play,.ghost{flex:1}
 .section{padding-top:38px}
 .episode-scroll{max-height:176px}
 h2{font-size:18px}
 .foot-inner{display:block;line-height:1.8}
}
</style>
</head>
<body>
<header class="sf-head">
  <div class="sf-head-inner">
    <details class="sf-mobile">
      <summary aria-label="打开菜单">
        <svg viewBox="0 0 24 24" width="22" height="22" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M4 7h16M4 12h16M4 17h16"></path></svg>
      </summary>
      <div class="sf-mobile-panel">
        <a href="/">首页</a>
        <a href="/filter">片库</a>
        <a href="/rank">榜单</a>
        <a href="/shortplay">短剧</a>
        <a href="/topic">专题</a>
        <a href="/live">直播</a>
        <a href="/search">搜索</a>
        <a href="/login">登录</a>
      </div>
    </details>
    <a class="sf-logo" href="/">{{.SiteName}}<span class="sf-logo-dot"></span></a>
    <nav class="sf-nav" aria-label="主导航">
      <a href="/">首页</a>
      <a href="/filter">片库</a>
      <a href="/rank">榜单</a>
      <a href="/shortplay">短剧</a>
      <a href="/topic">专题</a>
      <a href="/live">直播</a>
    </nav>
    <div class="sf-actions">
      <a class="sf-icon" href="/search" aria-label="搜索">
        <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="11" cy="11" r="7"></circle><path d="m20 20-3.5-3.5"></path></svg>
      </a>
      <a class="sf-icon" href="/login" aria-label="登录">
        <svg viewBox="0 0 24 24" width="21" height="21" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="8" r="4"></circle><path d="M4.5 21a7.5 7.5 0 0 1 15 0"></path></svg>
      </a>
    </div>
  </div>
</header>

<main>
  <section class="hero">
    <div class="hero-fallback"></div>
    {{if .Vod.HeroImage}}<img class="hero-bg" src="{{.Vod.HeroImage}}" alt="" loading="eager">{{else if .Vod.Poster}}<img class="hero-bg" src="{{.Vod.Poster}}" alt="" loading="eager">{{end}}
    <div class="hero-shade"></div>
    <div class="sf-page">
      <div class="copy">
        <p class="kicker">影视详情 · {{.SiteName}}</p>
        <h1>{{.Vod.Name}}</h1>
        <ul class="tags">
          {{if .Vod.Category}}<li>{{.Vod.Category}}</li>{{end}}
          {{if .Vod.Year}}<li>{{.Vod.Year}}</li>{{end}}
          {{if .Vod.Area}}<li>{{.Vod.Area}}</li>{{end}}
          {{if .Vod.Score}}<li class="score">{{.Vod.Score}}</li>{{end}}
          {{if .Vod.Remarks}}<li>{{.Vod.Remarks}}</li>{{end}}
        </ul>
        <p class="blurb">{{.Description}}</p>
        <div class="actions">
          {{if .PlayHref}}<a class="play" href="{{.PlayHref}}">播放</a>{{end}}
          <a class="ghost" href="/filter">更多影片</a>
        </div>
      </div>
    </div>
  </section>

  <div class="sf-page">
    {{range .Lines}}
    <section class="section">
      <div class="section-head">
        <h2>{{.Name}}</h2>
        <span class="count">{{len .Episodes}} 集</span>
      </div>
      <div class="episode-scroll">
        <div class="episodes">
          {{range .Episodes}}<a href="{{.Href}}" data-locked="{{if .Locked}}true{{else}}false{{end}}">{{.Label}}</a>{{end}}
        </div>
      </div>
    </section>
    {{end}}
  </div>
</main>

<footer class="foot">
  <div class="sf-page foot-inner">
    <span>本站内容来自公开采集，仅供演示与学习使用。</span>
    <span><a href="/">返回 {{.SiteName}}</a></span>
  </div>
</footer>
</body>
</html>
`))
