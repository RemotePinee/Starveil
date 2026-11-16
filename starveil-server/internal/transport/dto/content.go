package dto

// 内容域：专题、直播、评论、留言、弹幕。
// 对齐客户端 TopicDto / TopicDetailDto / LiveDto / LivePageDto / CommentDto / CmsDanmakuDto。

// TopicResp 是专题列表条目（GET /icciu_api.php/v1.topic/topicList 的 list 元素）。
//
// `topic_id` 在客户端是 **String**（旧页面把它塞进 Intent 传下去），
// 后端表里是 int：这里必须转成字符串，出数字会让整个分页解析失败。
type TopicResp struct {
	TopicID      string `json:"topic_id"`
	TopicName    string `json:"topic_name"`
	TopicPic     string `json:"topic_pic"`
	TopicBlurb   string `json:"topic_blurb"`
	TopicContent string `json:"topic_content"`
}

// TopicDetailResp —— GET /icciu_api.php/v1.topic/topicDetail
//
// 详情把影片直接内嵌成数组，没有分页：后端不认 page/limit 参数。
type TopicDetailResp struct {
	TopicName    string    `json:"topic_name"`
	TopicPic     string    `json:"topic_pic"`
	TopicBlurb   string    `json:"topic_blurb"`
	TopicContent string    `json:"topic_content"`
	TopicTag     string    `json:"topic_tag"`
	VodList      []VodItem `json:"vod_list"`
}

// LivePageResp —— GET /icciu_api.php/v1.zhibo
//
// 不用通用分页壳：客户端还要 `groups`（分类 + 每组数量），左侧分类栏一次拿全。
type LivePageResp struct {
	Total  int         `json:"total"`
	Page   int         `json:"page"`
	Limit  int         `json:"limit"`
	Groups []LiveGroup `json:"groups"`
	List   []LiveResp  `json:"list"`
}

// LiveResp 是一条直播。
//
// 字段名是 `img` 不是 `cover`：客户端 @SerialName 写死 `img`，出 `cover` 会得到空封面。
// `id` 用 int64：频道号可能超过 32 位。
type LiveResp struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Img   string `json:"img"`
	URL   string `json:"url"`
	Group string `json:"group"`
}

// LiveGroup 是直播分类；`group` 为空串表示「全部」，`count` 是该分类下的频道数。
type LiveGroup struct {
	Group string `json:"group"`
	Count int    `json:"count"`
}

// LiveGroupListResp —— GET /icciu_api.php/v1.zhibo/group（旧路径，客户端已合并进 LivePageResp）
type LiveGroupListResp struct {
	List []LiveGroup `json:"list"`
}

// CommentListResp —— GET /icciu_api.php/v1.comment
type CommentListResp struct {
	Total int           `json:"total"`
	Page  int           `json:"page"`
	Limit int           `json:"limit"`
	List  []CommentResp `json:"list"`
}

// CommentResp 是一条评论。
//
// 字段名必须是 `comment_id` / `user_nick_name` / `user_portrait`：
// 客户端读的是后端 join 用户表后的展示字段，不是嵌套的 user 对象。
// `created_at` 是秒级时间戳，仓库里存字符串，传输层换回来。
type CommentResp struct {
	CommentID    int    `json:"comment_id"`
	Content      string `json:"content"`
	UserNickName string `json:"user_nick_name"`
	UserPortrait string `json:"user_portrait"`
	CreatedAt    int64  `json:"created_at"`
}

// GbookListResp —— GET /icciu_api.php/v1.gbook（后台留言板，客户端只走 POST）
type GbookListResp struct {
	List []GbookResp `json:"list"`
}

// GbookResp 是一条留言；与评论同表，字段名跟着留言板走。
type GbookResp struct {
	GbookID      int    `json:"gbook_id"`
	Content      string `json:"content"`
	UserNickName string `json:"user_nick_name"`
	UserPortrait string `json:"user_portrait"`
	CreatedAt    int64  `json:"created_at"`
}

// DanmuListResp —— GET /icciu_api.php/v1.danmu
type DanmuListResp struct {
	List []DanmuResp `json:"list"`
}

// DanmuResp 的字段名与客户端 CmsDanmakuRowDto 一致，两个入口共用一种弹幕条目。
//
// `danmaku_time` 是**秒**且可带小数（客户端内部用毫秒，差 1000）；
// `danmaku_send_time` 才是秒级时间戳，别混用。
type DanmuResp struct {
	ID       int     `json:"danmaku_id"`
	Time     float64 `json:"danmaku_time"`
	Type     int     `json:"danmaku_type"`
	Color    string  `json:"danmaku_color"`
	Text     string  `json:"danmaku_text"`
	UserName string  `json:"user_name"`
	SendTime int64   `json:"danmaku_send_time"`
}

// DanmuCmsResp 是苹果CMS 弹幕接口（`/api.php/danmaku/get_list`）的响应。
//
// 不在 v1 响应壳里，成功码是 **code == 1**（不是 200）：
// 客户端 CmsDanmakuListDto 直接按这个形状解析。
type DanmuCmsResp struct {
	Code int           `json:"code"`
	Msg  string        `json:"msg"`
	Info *DanmuCmsInfo `json:"info"`
}

// DanmuCmsInfo 是 CMS 弹幕的分页容器（字段名是 rows，不是 list）。
type DanmuCmsInfo struct {
	Total int         `json:"total"`
	Rows  []DanmuResp `json:"rows"`
}

// DanmuCmsSendResp 是 CMS 发送弹幕的结果。
type DanmuCmsSendResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}
