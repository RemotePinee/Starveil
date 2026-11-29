package mysql

import (
	"embed"
	"fmt"
	"strings"
)

//go:embed queries/*.sql
var queryFS embed.FS

// 查询名常量：避免调用处写裸字符串，改名时编译器能兜住一半。
const (
	qVodList           = "vod_list"
	qVodCount          = "vod_count"
	qVodByID           = "vod_by_id"
	qVodBanner         = "vod_banner"
	qVodEpisodes       = "vod_episodes"
	qVodEpisodesLegacy = "vod_episodes_legacy"
	qVodByIDs          = "vod_by_ids"
	qCategoryAll       = "category_list"

	qBannerList = "banner_list"
	qBlockList  = "block_list"
	qBlockVods  = "block_vods"
	qLinkList   = "link_list"
	qSettingAll = "setting_all"
	// qAutoSpotlight 是未配置卡片位时自动切片的候选查询（排序片段在 Go 侧拼）。
	qAutoSpotlight = "auto_spotlight"
	qTopCategories = "top_categories"
	qPromotedVods  = "promoted_vods"
)

// query 返回 queries/<name>.sql 的内容（已剥离注释）。
//
// 读不到直接 panic：这是编译期资源，缺文件属于装配错误，不该等到请求时才暴露。
func query(name string) string {
	body, err := queryFS.ReadFile("queries/" + name + ".sql")
	if err != nil {
		panic(fmt.Sprintf("mysql: 缺少查询文件 %s.sql: %v", name, err))
	}
	return stripComments(string(body))
}

// stripComments 去掉整行的 SQL 注释。
//
// 为什么在加载时统一处理：查询文件是给人读的，注释里常有中文和括号；
// 原样发给 MySQL 时，只要有一行写错（例如把 `--` 写成 `//`）就是 1064 语法错误。
// 在调用点逐个小心并不可靠——把"注释不进 SQL"变成加载器的职责。
func stripComments(body string) string {
	lines := strings.Split(body, "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "--") || strings.HasPrefix(trimmed, "//") {
			continue
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// placeholders 生成 `?, ?, ?`，用于 IN 子句。
func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
