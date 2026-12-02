package dto

// 内容域：专题、直播、评论、留言、弹幕。
// 对齐客户端 TopicDto / TopicDetailDto / LiveDto / LivePageDto / CommentDto / DanmuDto。

// TopicResp 是专题列表条目（GET /api/v1.topic/topicList 的 list 元素）。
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

// TopicDetailResp —— GET /api/v1.topic/topicDetail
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

// LivePageResp —— GET /api/v1.zhibo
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

// LiveGroupListResp —— GET /api/v1.zhibo/group（旧路径，客户端已合并进 LivePageResp）
type LiveGroupListResp struct {
	List []LiveGroup `json:"list"`
}

// CommentListResp —— GET /api/v1.comment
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
	CommentID      int    `json:"comment_id"`
	Content        string `json:"content"`
	UserNickName   string `json:"user_nick_name"`
	UserPortrait   string `json:"user_portrait"`
	CreatedAt      int64  `json:"created_at"`
	ReplyTo        int64  `json:"reply_to"`
	ReplyToName    string `json:"reply_to_name"`
	ReplyToContent string `json:"reply_to_content"`
	UpCount        int    `json:"up_count"`
	DownCount      int    `json:"down_count"`
	MyVote         int    `json:"my_vote"`
}

// CommentVoteResp —— POST /api/v1.comment/vote
type CommentVoteResp struct {
	CommentID int64 `json:"comment_id"`
	UpCount   int   `json:"up_count"`
	DownCount int   `json:"down_count"`
	MyVote    int   `json:"my_vote"`
}

// GbookListResp —— GET /api/v1.gbook（后台留言板，客户端只走 POST）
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

// DanmuListResp —— GET /api/v1.danmu
//
// total 是**筛选后**的总数（这一集里当前账号可见的条数），不是本页条数：
// 客户端拿它显示「共 N 条」，用本页条数顶替时越翻越少。
type DanmuListResp struct {
	Total int         `json:"total"`
	List  []DanmuResp `json:"list"`
}

// DanmuResp 是 v1.danmu 的一条弹幕，字段名与客户端 DanmuDto 逐字对齐。
//
// `danmaku_time` 是**秒**且可带小数（客户端内部用毫秒，差 1000）；
// `danmaku_send_time` 才是秒级时间戳，别混用。
//
// `pending` 为 true 表示这条是当前账号自己发的、还没过审：只有作者本人看得到，
// 客户端据此显示「审核中」。它必须随行下发而不是由客户端猜——猜错的结果是
// 用户把已过审的弹幕当待审，或者反过来源源不断重发。
type DanmuResp struct {
	ID       int     `json:"danmaku_id"`
	Time     float64 `json:"danmaku_time"`
	Type     int     `json:"danmaku_type"`
	Color    string  `json:"danmaku_color"`
	Text     string  `json:"danmaku_text"`
	UserName string  `json:"user_name"`
	SendTime int64   `json:"danmaku_send_time"`
	Pending  bool    `json:"pending"`
}
