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
	qVodList     = "vod_list"
	qVodCount    = "vod_count"
	qVodByID     = "vod_by_id"
	qVodEpisodes = "vod_episodes"
	qVodRelated  = "vod_related"
	qCategoryAll = "category_list"
)

// query 返回 queries/<name>.sql 的内容（去掉首尾空白，保留内部注释）。
//
// 读不到直接 panic：这是编译期资源，缺文件属于装配错误，不该等到请求时才暴露。
func query(name string) string {
	body, err := queryFS.ReadFile("queries/" + name + ".sql")
	if err != nil {
		panic(fmt.Sprintf("mysql: 缺少查询文件 %s.sql: %v", name, err))
	}
	return strings.TrimSpace(string(body))
}

// placeholders 生成 `?, ?, ?`，用于 IN 子句。
func placeholders(n int) string {
	if n <= 0 {
		return ""
	}
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}
