package dto

// AssistantPlayTarget 是卡片可播目标。
type AssistantPlayTarget struct {
	// SID 是线路数组下标（vod.Source.Index），不是 v1.danmu 里的 sid；
	// 客户端直接当详情页 sourceIndex 用，不要拿它去查弹幕。
	SID int `json:"sid"`
	// Episode 是 1 起集号；客户端转详情下标时减 1。
	Episode int `json:"episode"`
}

// AssistantCard 是聊天结果卡片；字段沿用 VOD 命名，新增短剧标识与未收录状态。
type AssistantCard struct {
	VodID        int                  `json:"vod_id"`
	VodName      string               `json:"vod_name"`
	VodPic       string               `json:"vod_pic"`
	VodPicSlide  string               `json:"vod_pic_slide"`
	VodYear      string               `json:"vod_year"`
	VodArea      string               `json:"vod_area"`
	TypeName     string               `json:"type_name"`
	VodBlurb     string               `json:"vod_blurb"`
	VodScore     string               `json:"vod_score"`
	VodRemarks   string               `json:"vod_remarks,omitempty"`
	URLCount     int                  `json:"url_count"`
	IsShortPlay  bool                 `json:"is_shortplay,omitempty"`
	Availability string               `json:"availability,omitempty"`
	PlayTarget   *AssistantPlayTarget `json:"play_target"`
	Reason       string               `json:"reason"`
}
