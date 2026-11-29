package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	applog "github.com/RemotePinee/starveil-server/internal/platform/log"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/web/playpage"
)

// Web 播放页：GET /play/{vod_id}/{sid}/{nid}。
//
// 与 App 共用同一份数据与判定（`vod.Source.PlayKind`），差异只在"谁来播"：
//   - direct → 页面里的 <video> / hls.js；
//   - parse  → iframe 到解析站（苹果CSS 的 parse.js 同款做法，不需要 CORS 代理）；
//   - page   → 直接 iframe 第三方播放页；
//   - 其余   → 提示"在 App 内解锁/暂无可播地址"，绝不渲染一个空播放器。
//
// 付费墙沿用详情页那套判定（含未登录 = 游客），所以 Web 与 App 对"能不能看"
// 永远给同一个答案；Web 端没有登录入口，锁着的集就明确告诉用户去 App 看。

const playPageCacheControl = "no-store"

// PlayPage 渲染整页 HTML。
func (h *Vod) PlayPage(w http.ResponseWriter, r *http.Request) {
	vodID, okID := positivePathValue(r, "vod")
	if !okID {
		writePlayPageError(w, http.StatusNotFound, "影片不存在")
		return
	}

	detail, err := h.svc.Detail(r.Context(), vodID, 0)
	if errors.Is(err, mysql.ErrNotFound) {
		writePlayPageError(w, http.StatusNotFound, "影片不存在或已下架")
		return
	}
	if err != nil {
		applog.From(r.Context()).Error("播放页读取详情失败", "err", err.Error(), "vod_id", vodID)
		writePlayPageError(w, http.StatusInternalServerError, "服务暂时不可用")
		return
	}
	h.applyPlayGate(r, &detail)

	// sid 与接口一致 **0 起**（vod_episode.source_index）；nid 是剧集主键，1 起。
	// 两者越界都回落到第一条线路/第一集，而不是 404：删过一集也能打开播放页。
	source, episode := pickLineAndEpisode(detail.Sources, pathIntAllowZero(r, "sid"), pathInt(r, "nid"))
	page := buildPlayPage(vodID, detail, source, episode)
	page.Skin = h.loadSkin(r)
	// 红果中转 MP4 由 App 端解密：分享页是匿名无解密器的，硬播只会黑屏。
	// 命中后台配置就明确提示去 App，不渲染一个播不了的 <video>。
	if source != nil && episode != nil && h.loadPlayerInfo(r).MatchesHongguo(episode.URL) {
		page.Kind = "blocked"
		page.MediaURL = ""
		page.EmbedURL = ""
		page.OpenExternal = ""
		page.Notice = "这条线路是红果加密片源，网页播放器无法解密；请在 Starveil App 中观看。"
	}
	if !isCrawler(r.UserAgent()) {
		target := page.WatchHref
		if target == "" {
			target = fmt.Sprintf("/detail/%d", vodID)
		}
		http.Redirect(w, r, target, http.StatusFound) //nolint:gosec // target 来自站内 WatchHref 或 /detail/{vodID}，不含外部输入

		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", playPageCacheControl)
	// 解析站/第三方页面只在 frame 里跑；脚本只允许本站（play.js 是外链文件，不是内联）
	w.Header().Set("Content-Security-Policy",
		"default-src 'self'; img-src 'self' data: https:; media-src 'self' https: blob:; "+
			"frame-src 'self' https:; script-src 'self'; style-src 'self'; connect-src 'self' https:")
	if err := playpage.Render(w, page); err != nil {
		// 头已经发出去了，只能记日志；用户拿到的是半页
		applog.From(r.Context()).Error("播放页渲染失败", "err", err.Error(), "vod_id", vodID)
	}
}

// buildPlayPage 把领域数据摆成页面模型：判定在 [vod.Source.PlayKind]，这里只做映射。
func buildPlayPage(vodID int, detail vod.Detail, source *vod.Source, episode *vod.Episode) playpage.Page {
	page := playpage.Page{
		VodID:   vodID,
		VodName: detail.Name,
	}
	if source == nil || episode == nil {
		page.Notice = "这部影片还没有可播放的线路。"
		return page
	}
	page.EpisodeName = episode.Title
	page.WatchHref = watchHref(vodID, source.Index, episode.Number)
	page.Lines = buildLineLinks(vodID, detail.Sources, source.Index, episode.Number)
	page.Episodes = buildEpisodeLinks(vodID, source, episode.Number)
	page.Tip = source.Tip

	kind := source.PlayKind(*episode)
	page.Kind = string(kind)
	switch kind {
	case vod.PlayKindDirect:
		page.MediaURL = safeWebURL(episode.URL)
	case vod.PlayKindParse:
		page.EmbedURL = safeFrameURL(source.ParsePlayURL(*episode))
		page.Notice = lockedNotice(*episode)
	case vod.PlayKindPage:
		page.EmbedURL = safeFrameURL(episode.URL)
		page.Notice = lockedNotice(*episode)
	case vod.PlayKindJSON:
		// JSON 解析接口在浏览器里只会显示一段文本，不做假装能播的 iframe。
		// 仍然给一条"新窗口打开"：有些 JSON 接口在浏览器里会渲染成调试页，至少不是死路。
		page.Notice = "这条线路只配了 JSON 解析接口，网页端无法直接播放；请用 App，或在后台给这条线路补一个网页型解析地址。"
		page.OpenExternal = safeWebURL(source.JSONParseURL())
	default:
		page.Notice = lockedNotice(*episode)
		if page.Notice == "" {
			page.Notice = "这一集暂时没有可播放的地址。"
		}
	}
	page.OpenExternal = page.EmbedURL
	if kind == vod.PlayKindDirect && episode.URL != "" {
		page.OpenExternal = safeWebURL(episode.URL)
	}
	return page
}

// safeWebURL 只放行 http(s) 绝对地址或本站绝对路径；采集来的 javascript:/data: 不能进 href/media。
func safeWebURL(raw string) string {
	value := strings.TrimSpace(raw)
	if localPath(value) {
		return value
	}
	u, err := url.Parse(value)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return ""
	}
	return u.String()
}

// safeFrameURL 额外强制 https：生产页面是 https，iframe 的 http 混合内容会被浏览器拦。
func safeFrameURL(raw string) string {
	value := strings.TrimSpace(raw)
	if localPath(value) {
		return value
	}
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil {
		return ""
	}
	return u.String()
}

// localPath 只认本站绝对路径；`//host` 仍按外部 URL 交给上面的协议判断。
func localPath(value string) bool {
	return strings.HasPrefix(value, "/") && !strings.HasPrefix(value, "//") &&
		!strings.Contains(value, `\`) && !strings.ContainsAny(value, "\r\n")
}

// lockedNotice 是付费墙的统一措辞：Web 端没有登录入口，只能引导回 App。
func lockedNotice(episode vod.Episode) string {
	if !episode.Locked {
		return ""
	}
	return "这一集需要会员或在 App 内解锁后才能观看。"
}

// buildLineLinks 生成线路切换链接；sid 沿用 App 的 1 起下标。
func buildLineLinks(vodID int, sources []vod.Source, currentSID, nid int) []playpage.Line {
	lines := make([]playpage.Line, 0, len(sources))
	for _, s := range sources {
		label := s.Show
		if label == "" {
			label = s.From
		}
		lines = append(lines, playpage.Line{
			Label:  label,
			Href:   playHref(vodID, s.Index, nid),
			Active: s.Index == currentSID,
		})
	}
	return lines
}

// buildEpisodeLinks 生成选集；换集保留当前线路。
func buildEpisodeLinks(vodID int, source *vod.Source, currentNID int) []playpage.Episode {
	out := make([]playpage.Episode, 0, len(source.Episodes))
	for _, e := range source.Episodes {
		out = append(out, playpage.Episode{
			NID:    e.Number,
			Name:   e.Title,
			Href:   playHref(vodID, source.Index, e.Number),
			Active: e.Number == currentNID,
			Locked: e.Locked,
		})
	}
	return out
}

func playHref(vodID, sid, nid int) string {
	return "/play/" + strconv.Itoa(vodID) + "/" + strconv.Itoa(sid) + "/" + strconv.Itoa(nid)
}

// watchHref 指向 SPA 播放页：带登录态、试看与单集解锁，能发弹幕和评论。
// 分享页（/play/）保持匿名，只做 SEO 与"去 App/去网页看"的入口。
func watchHref(vodID, sid, nid int) string {
	return "/watch/" + strconv.Itoa(vodID) + "/" + strconv.Itoa(sid) + "/" + strconv.Itoa(nid)
}

// pickLineAndEpisode 按 sid（1 起）与 nid（剧集主键）定位；越界时回落到第一条线路/第一集，
// 让"删了一集还能打开播放页"成立，而不是 404。
func pickLineAndEpisode(sources []vod.Source, sid, nid int) (*vod.Source, *vod.Episode) {
	if len(sources) == 0 {
		return nil, nil
	}
	source := &sources[0]
	for i := range sources {
		if sources[i].Index == sid {
			source = &sources[i]
			break
		}
	}
	if len(source.Episodes) == 0 {
		return source, nil
	}
	episode := &source.Episodes[0]
	for i := range source.Episodes {
		if source.Episodes[i].Number == nid {
			episode = &source.Episodes[i]
			break
		}
	}
	return source, episode
}

// positivePathValue 读路径参数里的正整数；缺省或非法都按"不存在"处理。
func positivePathValue(r *http.Request, name string) (int, bool) {
	v := pathInt(r, name)
	return v, v > 0
}

// pathInt 读正整数路径参数；缺省、非数字、0 与负数都返回 0（调用方按"没给"处理）。
func pathInt(r *http.Request, name string) int {
	n := pathIntAllowZero(r, name)
	if n < 1 {
		return 0
	}
	return n
}

// pathIntAllowZero 读非负整数路径参数：sid 从 0 开始，0 是合法值。
func pathIntAllowZero(r *http.Request, name string) int {
	n, err := strconv.Atoi(r.PathValue(name))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// writePlayPageError 输出一段最小 HTML：播放页出错时不要让浏览器显示裸 JSON。
func writePlayPageError(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", playPageCacheControl)
	w.WriteHeader(status)
	_, _ = w.Write([]byte("<!DOCTYPE html><meta charset=\"utf-8\">" +
		"<title>Starveil</title><p style=\"font:16px/1.6 sans-serif;padding:24px\">" +
		message + "</p>"))
}
