package collect

type SourceItem struct {
	// 四个数字字段用 flexInt / flexString 收：同一字段在各家源站上的类型不一致
	// （1080zyku 的 vod_id 给字符串 "111008"，量子给数字 84646；vod_score 有的给 "0.0"、
	// 有的给 0.0）。用 int / string 硬接会让整个响应 unmarshal 失败——
	// 一个字段的形态问题升级成整条采集任务失败，比丢一个字段糟得多。
	VodID       flexInt    `json:"vod_id"`
	VodName     string     `json:"vod_name"`
	TypeID      flexInt    `json:"type_id"`
	TypeName    string     `json:"type_name"`
	VodPic      string     `json:"vod_pic"`
	VodRemarks  string     `json:"vod_remarks"`
	VodYear     string     `json:"vod_year"`
	VodArea     string     `json:"vod_area"`
	VodScore    flexString `json:"vod_score"`
	VodContent  string     `json:"vod_content"`
	VodHits     flexInt    `json:"vod_hits"`
	VodTime     string     `json:"vod_time"`
	VodPlayURL  string     `json:"vod_play_url"`
	VodPlayFrom string     `json:"vod_play_from"`

	VodSub         string  `json:"vod_sub"`
	VodClass       string  `json:"vod_class"`
	VodLang        string  `json:"vod_lang"`
	VodActor       string  `json:"vod_actor"`
	VodDirector    string  `json:"vod_director"`
	VodBlurb       string  `json:"vod_blurb"`
	VodPublishTime string  `json:"vod_publish_time"`
	VodPicSlide    string  `json:"vod_pic_slide"`
	VodIsEnd       flexInt `json:"vod_isend"`
	// vod_douban_id 不是所有源都有；有就存，匹配时优先于「片名+年份」。
	VodDoubanID flexInt `json:"vod_douban_id"`
}
