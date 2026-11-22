package handlers

import "strings"

// isCrawler 判断请求是否来自搜索引擎/分享预览。
//
// 人访问 /vod 或 /play 时统一跳到 React 页面，保证全站共用同一个顶栏与主题；
// 抓取器继续拿服务端渲染的完整 HTML，SEO 与分享卡片不受影响。
// 空 User-Agent 按抓取器处理，避免 Go 测试与命令行请求被 302。
func isCrawler(userAgent string) bool {
	ua := strings.ToLower(strings.TrimSpace(userAgent))
	if ua == "" {
		return true
	}
	for _, token := range []string{
		"bot", "spider", "crawl", "slurp", "facebookexternalhit",
		"twitterbot", "slackbot", "telegrambot", "whatsapp", "linkedin",
	} {
		if strings.Contains(ua, token) {
			return true
		}
	}
	return false
}
