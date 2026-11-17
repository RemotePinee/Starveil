package vod

import (
	"strings"
)

// 旧库 vod_play_from / vod_play_url 的分隔符（与 macCMS 一致）：
//
//	`$$$` 分隔播放源，`#` 分隔集数，`$` 分隔集名与地址。
//
// 例：m3u8$$$mp4
//
//	第1集$https://a/1.m3u8#第2集$https://a/2.m3u8$$$正片$https://b/1.mp4
const (
	sepSource = "$$$"
	sepEp     = "#"
	sepTitle  = "$"
)

// ParsePlaySources 把旧库的两段字符串解析成结构化播放源。
//
// 容错原则（旧数据脏，不能因为一条异常整片失败）：
//   - 空串 → 返回空；
//   - 源数量与集数分组数量不一致时，以集数分组为准，缺失的源名回退成"线路N"；
//   - 集条目没有 `$` 时整条当作 URL，集名自动编号；
//   - 任何一段为空都跳过，不会产生空集。
func ParsePlaySources(from, urls string) []Source {
	groups := splitNonEmpty(urls, sepSource)
	if len(groups) == 0 {
		return nil
	}
	names := splitNonEmpty(from, sepSource)

	out := make([]Source, 0, len(groups))
	for i, group := range groups {
		name := ""
		if i < len(names) {
			name = names[i]
		}
		/*
		 * 不兜底成「线路N」。
		 *
		 * 苹果CMS 里 from 就是 vod_play_from 的标签，缺了就是缺了；显示名由
		 * vodplayer.show_name 提供。这里编一个「线路1」会让入库的 source_name
		 * 变成假标识，之后永远匹配不到播放器配置，也看不出源站没给标签。
		 * 显示层由客户端兜底（空 show + 空 from 时显示「默认」）。
		 */
		episodes := parseEpisodes(group, i)
		if len(episodes) == 0 {
			continue
		}
		out = append(out, Source{Index: i, From: name, Episodes: episodes})
	}
	return out
}

// parseEpisodes 解析单个播放源下的集列表。
func parseEpisodes(group string, sourceIndex int) []Episode {
	items := splitNonEmpty(group, sepEp)
	out := make([]Episode, 0, len(items))
	for _, item := range items {
		title, url := splitTitleURL(item)
		if url == "" {
			continue
		}
		out = append(out, Episode{
			SourceIndex: sourceIndex,
			Number:      len(out) + 1,
			Title:       title,
			URL:         url,
		})
	}
	return out
}

// splitTitleURL 拆分「集名$地址」；没有 `$` 时整条当地址。
//
// 用 SplitN(…, 2) 而不是 Split：地址里允许出现 `$`（个别资源站会这样），
// 只有第一个 `$` 是分隔符。
func splitTitleURL(item string) (title, url string) {
	parts := strings.SplitN(item, sepTitle, 2)
	if len(parts) == 2 {
		return strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
	}
	return "", strings.TrimSpace(item)
}

// splitNonEmpty 按分隔符切分并丢掉空段（含纯空白）。
func splitNonEmpty(s, sep string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	raw := strings.Split(s, sep)
	out := make([]string, 0, len(raw))
	for _, part := range raw {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
