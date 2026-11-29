package dto

// 影片域：列表 / 详情 / 分类 / 榜单 / 播放进度。
// 对齐客户端 VodDto、VodTypeDto、RankDto、ProgressDto。

// VodItem 同时用于列表条目、详情、榜单条目与专题内嵌影片。
//
// 客户端 VodDto 的 `vod_score` 声明为 String?，而仓库里是 float64：
// 这里按字符串出（"8.5"），转成数字会让客户端拿到 null。
type VodItem struct {
	ID           int    `json:"vod_id"`
	Name         string `json:"vod_name"`
	Poster       string `json:"vod_pic"`
	VodPicSlide  string `json:"vod_pic_slide,omitempty"`
	VodPicBanner string `json:"vod_pic_banner,omitempty"`
	Remarks      string `json:"vod_remarks"`
	Year         string `json:"vod_year"`
	Area         string `json:"vod_area"`
	Score        string `json:"vod_score"`
	// Hits 是该条目在当前查询口径下的播放次数：榜单接口里是**时间窗内**的热度，
	// 列表/详情里是全量累计值。客户端榜单行据此显示真实热度。
	Hits           int          `json:"vod_hits"`
	Blurb          string       `json:"vod_blurb"`
	TypeID         int          `json:"type_id"`
	TypeName       string       `json:"type_name"`
	TypeParentName string       `json:"type_parent_name"`
	PlayList       []PlaySource `json:"vod_play_list"`
	// VodRelated 是详情页优化后的相关影片；用 omitempty 兼容无相关数据时不改现有契约快照。
	VodRelated []VodItem `json:"vod_related,omitempty"`
	// GateDegraded 只可能在详情里出现：付费墙判定失败（查询报错，或判定条数与
	// 集数对不上）时置真，此时所有集都按未解锁下发。
	//
	// 为什么需要它：真实"没买"与"判定挂了"的响应原本一模一样，已付费用户看到的
	// 就是"会员失效"并去投诉。客户端据此显示"播放信息获取失败，正在重试"，
	// 并自动重拉一次详情——重拉成功就是短暂故障，失败才让用户找客服。
	// 用 omitempty：判定正常时整个键不出现，契约快照不会因为新增字段而变红。
	GateDegraded bool `json:"gate_degraded,omitempty"`
}

// PlaySource 是一个播放源。
//
// 与苹果CMS 对齐的三段：
//   - From      线路标识，就是 vod_play_from 里的标签（hema / ncat / youku…）
//   - Show      给人看的名字，来自 vodplayer.show_name；空时客户端回落显示 From
//   - NeedParse 1 = 用 ParseURL 拼地址再播，0 = 直链直接播
//
// PlayerInfo 留给全站通用规则（自定义头、红果解密）；线路级的解析配置在上面
// 三个字段里，两者不混用。
type PlaySource struct {
	SID       int    `json:"sid"`
	From      string `json:"from"`
	Show      string `json:"show"`
	NeedParse int    `json:"need_parse"`
	// HasPlayer 线路在 vodplayer 表里有配置。客户端据此决定"按配置播"还是"按 URL 猜"。
	HasPlayer bool `json:"has_player"`
	// ParseURL 是网页型解析站（Web 端 iframe）；ParseJSONURL 是返回 JSON 的接口（App 直取）。
	// 两个都配时 App 优先 JSON、Web 优先网页，由各端自己选。
	ParseURL     string `json:"parse_url"`
	ParseJSONURL string `json:"parse_json_url,omitempty"`
	Tip          string `json:"tip"`
	URLCount     int    `json:"url_count"`
	// EpisodeCount / BrokenCount 是线路完整度：客户端据此排序与提示缺集。
	EpisodeCount int        `json:"episode_count"`
	BrokenCount  int        `json:"broken_count"`
	URLs         []PlayURL  `json:"urls"`
	PlayerInfo   PlayerInfo `json:"player_info"`
}

// PlayURL 是单集；`nid` 是后端主键，播放页与购买接口都按它定位。
//
// Locked 表示这一集在**本次请求**里被付费墙锁着：URL 可能为空（完全不给地址），
// 也可能是只带试看窗口的签名地址。付费墙关闭、已解锁、会员时它是 false，
// 用 omitempty 省掉这个键——老客户端没有这个字段，少一个键比多一个键更安全，
// 也让契约快照在客户端补字段之前保持逐字节不变。
type PlayURL struct {
	NID    int    `json:"nid"`
	Name   string `json:"name"`
	URL    string `json:"url"`
	Locked bool   `json:"locked,omitempty"`
}

// PlayerInfo 是播放器配置，客户端只透传给解析器，不做语义解释。
type PlayerInfo struct {
	Parse2       string `json:"parse2"`
	Features     string `json:"features"`
	IsSetHead    string `json:"issethead"`
	Headers      string `json:"headers"`
	Hongguo      string `json:"hongguo"`
	HongguoMatch string `json:"hongguo_match"`
	// PlayLocked 与 Hongguo 同风格："1" = 这条线路里有任意一集被付费墙锁着，
	// "0" = 全开。播放页据此直接进解锁面板，不必先遍历 urls。
	// 同样用 omitempty：只有真正下发过判定结果（handler 组装）时才出现。
	PlayLocked string `json:"play_locked,omitempty"`
}

// VodTypeListResp —— GET /api/v1.vod/types
type VodTypeListResp struct {
	List []VodType `json:"list"`
}

// VodType 是分类节点。
//
// `type_pid` 客户端用来拼父分类名；`extend` 是四维筛选维度，后端没有配置表，
// 出 null —— 客户端三种情况（缺省 / {} / null）都降级成空列表。
type VodType struct {
	TypeID   int            `json:"type_id"`
	TypeName string         `json:"type_name"`
	TypePID  int            `json:"type_pid"`
	Extend   *VodTypeExtend `json:"extend"`
}

// VodTypeExtend 是分类的可选筛选值。
type VodTypeExtend struct {
	Area  []string `json:"area"`
	Year  []string `json:"year"`
	Class []string `json:"class"`
	Lang  []string `json:"lang"`
}

// RankBoardResp —— GET /api/v1.vod/vodphb
//
// 只有 list，没有 total：客户端靠"本次返回条数"判断还有没有下一页，
// 补一个恒为 0 的 total 反而会让它误判到底了。
type RankBoardResp struct {
	List []VodItem `json:"list"`
}

// RankCatalogResp —— GET /api/v1.vod/vodPhbAll
//
// `zhui` 与 `list` 都是「分类 -> 影片」两层结构。客户端会丢掉
// `vod_type_id == 0` 或名字为空的分组（标签画不出来），所以分组必须带真实分类。
type RankCatalogResp struct {
	Zhui []RankGroup `json:"zhui"`
	List []RankGroup `json:"list"`
}

// RankGroup 是榜单里的一组分类影片。
//
// 字段名用 `vod_type_*`（客户端 @SerialName 的原值，也是最初契约）；
// 客户端另外用 @JsonNames 兼容 `type_*`，服务端只出这一套。
type RankGroup struct {
	TypeID    int       `json:"vod_type_id"`
	TypeName  string    `json:"vod_type_name"`
	TypeImage string    `json:"vod_type_img"`
	Vods      []VodItem `json:"vod_list"`
}

// VideoProgressResp —— GET /api/v1.vod/videoProgress
//
// `progress_sec` 是当前播放位置（秒），不是累计时长；`updated_at` 是秒级时间戳。
type VideoProgressResp struct {
	VodID        int    `json:"vod_id"`
	VodName      string `json:"vod_name"`
	VodPic       string `json:"vod_pic"`
	VodPicSlide  string `json:"vod_pic_slide,omitempty"`
	TypeName     string `json:"type_name"`
	VodClass     string `json:"vod_class"`
	SourceIndex  int    `json:"source_index"`
	EpisodeIndex int    `json:"episode_index"`
	ProgressSec  int    `json:"progress_sec"`
	UpdatedAt    int64  `json:"updated_at"`
}

// VideoProgressListResp —— GET /api/v1.user/videoProgressList
type VideoProgressListResp struct {
	List []VideoProgressResp `json:"list"`
}
