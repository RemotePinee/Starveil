package vod

import (
	"net/url"
	"strings"
)

// PlayKind 是"这一集该用哪种方式播"的判定结果。
//
// 语义与苹果CMS 的播放器模型一一对应（`static/player/parse.js` 等），
// **以服务端为准**：Web 播放页直接照它渲染，客户端不重新解释一遍——
// 两端各猜一次，迟早出现"App 能播、Web 播不了"且没人说得清原因。
type PlayKind string

const (
	// PlayKindDirect 直链媒体（m3u8 / mp4 / flv…），交给 HTML5 播放器或播放内核。
	PlayKindDirect PlayKind = "direct"
	// PlayKindParse 需要在解析站里播：`parse_url` + 原始地址，整页 iframe 进去。
	// 解析站在它自己的 origin 里渲染播放器，所以浏览器端既没有 CORS 也没有嗅探需求。
	PlayKindParse PlayKind = "parse"
	// PlayKindJSON 解析接口返回的是 JSON（客户端用 OkHttp 直取再取 url 字段）。
	// 浏览器里 iframe 一个 JSON 接口只会看到一段文本，所以 Web 端明确不支持：
	// 要么在 App 内看，要么给这条线路换一个"网页型"解析站。
	PlayKindJSON PlayKind = "json"
	// PlayKindPage 地址本身就是一个网页播放页（第三方 iframe 播放器），直接嵌入。
	PlayKindPage PlayKind = "page"
	// PlayKindExternal 没有可用地址：付费墙锁着、采集缺集，或配置指向外站需新窗口打开。
	// 调用方据此展示提示，而不是渲染一个空播放器。
	PlayKindExternal PlayKind = "external"
)

// mediaExtensions 是"能直接喂播放器"的扩展名白名单（小写，含点）。
//
// 和客户端 `ParseRules.isDirectLink` 同一口径：宁可漏判成 page（iframe 里通常也能播），
// 也不要把网页当媒体地址塞给 `<video>`——那会得到一个永远转圈的黑屏。
var mediaExtensions = map[string]bool{
	".m3u8": true,
	".mp4":  true,
	".flv":  true,
	".mkv":  true,
	".webm": true,
	".mov":  true,
	".ts":   true,
	".m4v":  true,
}

// PlayKind 判断这一集怎么播。
//
// 判定顺序（与后台"播放器配置优先"的约定一致）：
//  1. 没有地址（付费墙锁着/缺集）→ external，页面给提示而不是空播放器；
//  2. 线路有配置且 need_parse=1 且填了解析地址 → parse；
//  3. 其余情况看地址本身：是媒体扩展名 → direct，否则 → page。
//
// 第 3 步是给"没有播放器配置的老数据"的兜底：运营关掉解析（need_parse=0）后，
// 直链会走到这里；而地址是网页时（第三方 iframe）也不会被误当媒体。
func (s Source) PlayKind(ep Episode) PlayKind {
	raw := strings.TrimSpace(ep.URL)
	if raw == "" {
		return PlayKindExternal
	}
	if s.NeedParse == 1 && strings.TrimSpace(s.ParseURL) != "" {
		if usesJSONParse(s.ParseURL) {
			return PlayKindJSON
		}
		return PlayKindParse
	}
	if isMediaURL(raw) {
		return PlayKindDirect
	}
	return PlayKindPage
}

// usesJSONParse 判断解析接口是不是"返回 JSON"的那种。
//
// 与客户端 `ParseRules.usesJsonEndpoint` 同一组标记（含 `json` 或 `..`）：
// 两端必须同判，否则会出现"App 能播、Web 把 JSON 原文 iframe 出来"。
func usesJSONParse(parseURL string) bool {
	lower := strings.ToLower(parseURL)
	return strings.Contains(lower, "json") || strings.Contains(parseURL, "..")
}

// isMediaURL 只看路径后缀，忽略 query/fragment：CDN 常在地址后挂签名参数。
func isMediaURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		// 解析不了就按网页处理：嵌入失败至少还能看见解析站自己的报错
		return false
	}
	path := strings.ToLower(u.Path)
	if idx := strings.LastIndex(path, "."); idx >= 0 {
		return mediaExtensions[path[idx:]]
	}
	return false
}

// ParsePlayURL 拼出解析站地址：`parse_url` + 原始播放地址。
//
// 与苹果CMS `MacPlayer.Parse + PlayUrl` 同形。原始地址含 `&`/`#` 时先编码，
// 否则被当成解析站自己的参数截断（解析站会收到一个不完整的地址）。
func (s Source) ParsePlayURL(ep Episode) string {
	base := strings.TrimSpace(s.ParseURL)
	if base == "" {
		return ""
	}
	target := strings.TrimSpace(ep.URL)
	if strings.ContainsAny(target, "&#") {
		target = url.QueryEscape(target)
	}
	return base + target
}
