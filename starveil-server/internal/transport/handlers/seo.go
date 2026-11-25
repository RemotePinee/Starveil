package handlers

import (
	"encoding/xml"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/web/vodpage"
)

// SEO 提供搜索引擎入口：/robots.txt、/sitemap.xml、/vod/{id} 的服务端渲染页。
//
// 这些页面不登录、不带付费墙地址，只负责让抓取器拿到标题、简介、海报与选集链接；
// 播放仍走 /play/{vod}/{sid}/{nid}，由同一套付费墙判定。
type SEO struct {
	vods      *service.VodService
	home      *service.HomeService
	adminBase string

	mu            sync.Mutex
	sitemapCache  []byte
	sitemapExpiry time.Time
}

// NewSEO 构造 SEO 处理器。
func NewSEO(vods *service.VodService, home *service.HomeService, adminBase string) *SEO {
	if adminBase == "" {
		adminBase = "/admin/"
	}
	return &SEO{vods: vods, home: home, adminBase: adminBase}
}

// ServeHTTP 按路径分发三个入口；由 transport 以 GET 模式分别挂载。
func (h *SEO) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/robots.txt":
		h.robots(w, r)
	case "/sitemap.xml":
		h.sitemap(w, r)
	default:
		h.vod(w, r)
	}
}

const sitemapTTL = 10 * time.Minute

// maxSitemapPages 防止库异常时无限翻页：60 条/页 × 500 = 3 万条。
const maxSitemapPages = 500

func (h *SEO) robots(w http.ResponseWriter, r *http.Request) {
	_, base, _ := h.site(r)
	var b strings.Builder
	b.WriteString("User-agent: *\n")
	b.WriteString("Disallow: /admin/\n")
	b.WriteString("Disallow: /api/\n")
	b.WriteString("Disallow: /me/\n")
	b.WriteString("Allow: /\n")
	if base != "" {
		b.WriteString("Sitemap: " + base + "/sitemap.xml\n")
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write([]byte(b.String()))
}

func (h *SEO) sitemap(w http.ResponseWriter, r *http.Request) {
	_, configuredBase, _ := h.site(r)
	base := configuredBase
	if base == "" {
		base = requestBase(r)
	}
	// 站点地址固定时缓存整份；按 Host 兜底时不缓存，避免把 A 域名的 URL 发给 B。
	cacheable := configuredBase != ""
	if cacheable {
		h.mu.Lock()
		if len(h.sitemapCache) > 0 && time.Now().Before(h.sitemapExpiry) {
			cached := h.sitemapCache
			h.mu.Unlock()
			writeXML(w, cached)
			return
		}
		h.mu.Unlock()
	}

	body, err := h.buildSitemap(r, base)
	if err != nil {
		applog.From(r.Context()).Error("生成 sitemap 失败", "err", err.Error())
		http.Error(w, "sitemap unavailable", http.StatusInternalServerError)
		return
	}
	if cacheable {
		h.mu.Lock()
		h.sitemapCache = body
		h.sitemapExpiry = time.Now().Add(sitemapTTL)
		h.mu.Unlock()
	}
	writeXML(w, body)
}

func (h *SEO) buildSitemap(r *http.Request, base string) ([]byte, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	appendURL(&b, base+"/")

	for page := 1; page <= maxSitemapPages; page++ {
		result, err := h.vods.List(r.Context(), vod.Filter{Page: page, Limit: vod.MaxLimit})
		if err != nil {
			return nil, err
		}
		for _, item := range result.Items {
			appendURL(&b, fmt.Sprintf("%s/vod/%d", base, item.ID))
		}
		if len(result.Items) == 0 || page*vod.MaxLimit >= result.Total {
			break
		}
	}
	b.WriteString("</urlset>\n")
	return []byte(b.String()), nil
}

func appendURL(b *strings.Builder, loc string) {
	b.WriteString("<url><loc>")
	_ = xml.EscapeText(b, []byte(loc))
	b.WriteString("</loc></url>\n")
}

func writeXML(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=600")
	_, _ = w.Write(body)
}

func (h *SEO) vod(w http.ResponseWriter, r *http.Request) {
	raw := strings.TrimPrefix(r.URL.Path, "/vod/")
	id, err := strconv.Atoi(strings.Trim(raw, "/"))
	if err != nil || id <= 0 {
		http.NotFound(w, r)
		return
	}
	if !isCrawler(r.UserAgent()) {
		http.Redirect(w, r, fmt.Sprintf("/detail/%d", id), http.StatusFound)
		return
	}
	detail, err := h.vods.Detail(r.Context(), id, 0)
	if errors.Is(err, mysql.ErrNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		applog.From(r.Context()).Error("详情页渲染失败", "vod_id", id, "err", err.Error())
		http.Error(w, "service unavailable", http.StatusInternalServerError)
		return
	}

	name, base, accent := h.site(r)
	if name == "" {
		name = "Starveil"
	}
	if base == "" {
		base = requestBase(r)
	}
	hero := heroImageOf(base, detail)
	page := vodpage.Page{
		SiteName:    name,
		Canonical:   fmt.Sprintf("%s/vod/%d", base, id),
		Title:       detail.Name + " - " + name,
		Description: descriptionOf(detail),
		Accent:      accent,
		Vod: vodpage.Vod{
			ID: detail.ID, Name: detail.Name,
			Poster:    absoluteImage(base, detail.Poster),
			HeroImage: hero,
			Year:      detail.Year, Area: detail.Area, Score: detail.Score,
			Remarks: detail.Remarks, Category: detail.Category,
		},
		Lines: linesOf(detail.ID, detail.Sources),
	}
	page.PlayHref = firstEpisodeHref(page.Lines)
	page.OgImage = hero
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; img-src 'self' https: data:; style-src 'unsafe-inline'; "+
			"script-src 'none'; base-uri 'none'; frame-ancestors 'none'")
	if err := vodpage.Render(w, page); err != nil {
		applog.From(r.Context()).Error("详情页模板失败", "vod_id", id, "err", err.Error())
	}
}

func linesOf(vodID int, sources []vod.Source) []vodpage.Line {
	lines := make([]vodpage.Line, 0, len(sources))
	for _, source := range sources {
		name := source.Show
		if name == "" {
			name = source.From
		}
		episodes := make([]vodpage.Episode, 0, len(source.Episodes))
		for _, ep := range source.Episodes {
			label := ep.Title
			if label == "" {
				label = fmt.Sprintf("第 %d 集", ep.Number)
			}
			episodes = append(episodes, vodpage.Episode{
				Label:  label,
				Href:   fmt.Sprintf("/watch/%d/%d/%d", vodID, source.Index, ep.Number),
				Locked: ep.Locked,
			})
		}
		lines = append(lines, vodpage.Line{Name: name, Episodes: episodes})
	}
	return lines
}

// descriptionOf 优先用简介；没有简介时给一句可索引的描述，不用空串。
func descriptionOf(d vod.Detail) string {
	if text := strings.TrimSpace(d.Blurb); text != "" {
		return text
	}
	return fmt.Sprintf("在线观看《%s》，%s%s%s。", d.Name, d.Year, d.Area, d.Category)
}

func (h *SEO) site(r *http.Request) (name, base, accent string) {
	cfg, err := h.home.Startup(r.Context())
	if err != nil {
		return "", "", ""
	}
	return strings.TrimSpace(cfg.Settings["site_name"]), strings.TrimRight(strings.TrimSpace(cfg.Settings["site_url"]), "/"),
		themeAccent(cfg.Settings["app_theme_ui"])
}

// requestBase 在没配站点地址时按请求推导绝对地址；反代后的协议看 X-Forwarded-Proto。
func requestBase(r *http.Request) string {
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func absoluteImage(base, poster string) string {
	if poster == "" || strings.HasPrefix(poster, "http://") || strings.HasPrefix(poster, "https://") {
		return poster
	}
	if strings.HasPrefix(poster, "/") {
		return base + poster
	}
	return base + "/" + poster
}

// heroImageOf 按「横图 -> 幻灯片图 -> 竖图」顺序挑出首个非空绝对地址。
func heroImageOf(base string, d vod.Detail) string {
	for _, candidate := range []string{d.Backdrop, d.BannerPic, d.Poster} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return absoluteImage(base, trimmed)
		}
	}
	return ""
}

// firstEpisodeHref 取第一条线路的第一集；没有可播集时返回空串，模板不渲染按钮。
func firstEpisodeHref(lines []vodpage.Line) string {
	for _, line := range lines {
		if len(line.Episodes) > 0 {
			return line.Episodes[0].Href
		}
	}
	return ""
}
