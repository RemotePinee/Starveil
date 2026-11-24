package collect

import "strconv"

// FetchQuery 是一次抓取的参数集合。
//
// 之前是六个位置参数、加一个参数就要改全部调用点，而且 string/int 挨着传
// 很容易把 apiType 和 page 写反。收成一个结构体，谁用谁填。
type FetchQuery struct {
	Page int
	// RecentHours > 0 时只取该时段内更新的（苹果CMS 的 h）。
	RecentHours int
	// Keyword 非空时按片名搜索（苹果CMS 的 wd）。
	Keyword string
	// SourceTypeID > 0 时只取该源站分类（苹果CMS 的 t）。
	//
	// 标准协议里的分类过滤参数，单值：逗号多分类不是标准行为，
	// 实测多家实现都会退化成"不过滤"，所以这里只接受一个 id。
	SourceTypeID int
	// Extra 是采集源上配置的附加查询串（collect_param）。
	Extra string
}

// fetchParams 把一次抓取的条件翻译成源站查询参数。
//
// 抽成纯函数是为了能直接断言「哪个条件进了哪个参数」——
// 之前 wd 被调用方手动拼进 extra，拼错编码就会静默搜不到，
// 而这种错误在集成测试里只表现为「结果少了」，很难定位。
func fetchParams(ac, format string, q FetchQuery) map[string]string {
	params := map[string]string{
		"ac": ac,
		"pg": strconv.Itoa(q.Page),
		"at": format,
	}
	/*
	 * h = 只取最近 N 小时内更新过的条目，苹果CMS 的 Provide::vod 支持这个参数。
	 * 定时任务用它做增量采集：每天跑一次只拉当天更新的，比全量翻几百页快得多。
	 */
	if q.RecentHours > 0 {
		params["h"] = strconv.Itoa(q.RecentHours)
	}
	// wd = 按片名搜索（苹果CMS 的 Provide::vod 参数）。
	// 不在这里做转义：buildURL 走 url.Values.Encode，中文与空格都交给它。
	if q.Keyword != "" {
		params["wd"] = q.Keyword
	}
	// t = 源站分类 id（苹果CMS 标准参数）：只翻这个分类的片子。
	// 与 IDs 互斥：给了具体 id 就按 id 取详情，不按分类翻页。
	if q.SourceTypeID > 0 {
		params["t"] = strconv.Itoa(q.SourceTypeID)
	}
	return params
}
