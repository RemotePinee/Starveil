package dto

// AssistantPlayTarget 是卡片可播目标。
type AssistantPlayTarget struct {
	SID     int `json:"sid"`
	Episode int `json:"episode"`
}

// AssistantCard 是聊天结果卡片；字段沿用 VOD 命名。
type AssistantCard struct {
	VodID       int                  `json:"vod_id"`
	VodName     string               `json:"vod_name"`
	VodPic      string               `json:"vod_pic"`
	VodPicSlide string               `json:"vod_pic_slide"`
	VodYear     string               `json:"vod_year"`
	VodArea     string               `json:"vod_area"`
	TypeName    string               `json:"type_name"`
	VodBlurb    string               `json:"vod_blurb"`
	VodScore    string               `json:"vod_score"`
	URLCount    int                  `json:"url_count"`
	PlayTarget  *AssistantPlayTarget `json:"play_target"`
	Reason      string               `json:"reason"`
}
