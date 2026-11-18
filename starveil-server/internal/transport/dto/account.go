package dto

// 账号域：登录态、资料、签到、任务、分享、收藏、试看、会员组、上传、设备登录。
// 对齐客户端 UserDto / PointsDto / FavoriteDto / TrySeeDto / PayDto / AvatarDto / DeviceLoginDto。

// UserInfoResp —— GET /icciu_api.php/v1.user/detail（登录、注册、找回密码的 data 同形）
//
// 客户端 UserInfoDto 的每个字段都带默认值，缺字段不会报错，只会让页面显示 0/空；
// 所以这里把客户端会读的字段全部列出来，缺一个就等于那个功能没有数据。
type UserInfoResp struct {
	UserID        int    `json:"user_id"`
	UserName      string `json:"user_name"`
	UserNickName  string `json:"user_nick_name"`
	UserPortrait  string `json:"user_portrait"`
	PortraitThumb string `json:"user_portrait_thumb"`
	GroupID       int    `json:"group_id"`
	UserLevel     string `json:"user_level"`
	// points 与 user_points 客户端都读：前者是积分页的大数字，后者是用户中心余额。
	Points       int    `json:"points"`
	UserPoints   int    `json:"user_points"`
	PointsFrozen int    `json:"user_points_froze"`
	Gold         string `json:"user_gold"`
	// ViewSeconds 是累计观看秒数；客户端声明为 Long，出字符串会整包解析失败。
	ViewSeconds int64 `json:"view_seconds"`
	// IsVIP：客户端用 JsonElement 接，true/false 与 1/0 都认。
	// 这里出 JSON 布尔，与旧插件的 bean（boolean）一致。
	IsVIP     bool           `json:"is_vip"`
	Status    int            `json:"user_status"`
	EndTime   int64          `json:"user_end_time"`
	ViewCount string         `json:"user_view_count"`
	IsAgents  string         `json:"is_agents"`
	Group     *UserGroupResp `json:"group"`
}

// UserGroupResp 是会员组。`group_type` 是形如 ",1,6,7," 的逗号串，
// 权限判定在客户端领域层，服务端原样透传不解析。
type UserGroupResp struct {
	GroupID          int    `json:"group_id"`
	GroupName        string `json:"group_name"`
	GroupStatus      int    `json:"group_status"`
	GroupType        string `json:"group_type"`
	GroupPointsDay   int    `json:"group_points_day"`
	GroupPointsWeek  int    `json:"group_points_week"`
	GroupPointsMonth int    `json:"group_points_month"`
	GroupPointsYear  int    `json:"group_points_year"`
	GroupPointsFree  int    `json:"group_points_free"`
}

// SignStateResp —— GET /icciu_api.php/v1.user/sign
//
// `signed` 客户端声明为 Int：这里出 1/0，出布尔会让整个响应解析失败。
type SignStateResp struct {
	Points     int `json:"points"`
	Signed     int `json:"signed"`
	SignPoints int `json:"sign_points"`
}

// ScoreResp —— 签到 / 领任务 / 分享 / 上报观看时长的返回体。
//
// `score` 是**字符串**：客户端按 `score.toIntOrNull()` 读，还保留
// "score != "0" 才提示获得积分" 的老行为，出数字会解析失败。
type ScoreResp struct {
	Score string `json:"score"`
}

// PointsTaskResp 是一条今日任务。
//
// `done` 与 `claimed` 都是 Int（1/0）：`done` 表示今日进度已达标，
// `claimed` 才是"奖励已领取"，两者不能合并——合并了 UI 会把能领的任务显示成已领。
type PointsTaskResp struct {
	Key      string `json:"key"`
	Title    string `json:"title"`
	Points   int    `json:"points"`
	Done     int    `json:"done"`
	Target   int    `json:"target"`
	Progress int    `json:"progress"`
	Claimed  int    `json:"claimed"`
}

// PointsTaskListResp —— GET /icciu_api.php/v1.user/task
type PointsTaskListResp struct {
	List []PointsTaskResp `json:"list"`
}

// ShareInfoResp —— GET /icciu_api.php/v1.user/shareInfo
type ShareInfoResp struct {
	ShareURL         string `json:"share_url"`
	ShareLogo        string `json:"share_logo"`
	ShareTitle       string `json:"share_title"`
	ShareDescription string `json:"share_description"`
}

// FavoriteResp 是收藏列表的一行（GET /icciu_api.php/v1.user/favs）。
//
// 字段名用插件扁平格式 `vod_id` / `title` / `poster` / `created_at`：
// 客户端 mapper 优先读这四个，读不到才退回旧 macCMS 的嵌套 `data`。
// 只出嵌套格式的后果是标题空、vod_id 全 0（取消一条看着像取消一整列）。
type FavoriteResp struct {
	VodID     int    `json:"vod_id"`
	Title     string `json:"title"`
	Poster    string `json:"poster"`
	CreatedAt int64  `json:"created_at"`
}

// TrySeeResp —— GET /icciu_api.php/v1.user/checkVodTrySee
//
// 内层 code/msg 是播放页提示码（旧样例 code=1 / "开启试看模式"），不是成功判定：
// 外层壳的 code==200 才是成功，客户端不拿它判 200。
//
// 能力位（member_enabled / can_vip / can_points / can_ad）用 *int，null 与 0 语义不同：
// null 是"服务端没说"，客户端会退回"需付费就给积分按钮"的老推断；现在需解锁的集
// 一律下发明确的 0/1，免费集（status=0）维持 null——那种集没有解锁入口可画。
// points_price 是**这一集的**解锁单价（按片定价之后同站不同剧不同价），
// 0 表示后台没配价，此时 can_points 必须为 0：否则按钮会出现，点下去必然报"暂未开放"。
//
// 已删除两个空字段：`trysee`（分钟口径，早期版本就恒发 0）与 `user_video`
// （"剩余免费次数"，Go 与旧 PHP 两个后端都从未计算过，配额功能并不存在）。
// 契约里留一个永远为 0 的字段，只会让人以为功能在、只是没配。
type TrySeeResp struct {
	Code          int    `json:"code"`
	Msg           string `json:"msg"`
	TrySeeSeconds int    `json:"trysee_seconds"`
	Status        int    `json:"status"`
	MemberEnabled *int   `json:"member_enabled"`
	CanVIP        *int   `json:"can_vip"`
	CanPoints     *int   `json:"can_points"`
	CanAd         *int   `json:"can_ad"`
	PointsPrice   int    `json:"points_price"`
}

// MemberGroupCatalogResp —— GET /icciu_api.php/v1.user/groups
//
// `list` 是**对象不是数组**：键是组 id 的字符串，客户端只读键 "3" 的 VIP 组。
type MemberGroupCatalogResp struct {
	List map[string]MemberGroupResp `json:"list"`
}

// MemberGroupResp 是价目表里的一个会员组。
//
// 两套价格同时下发，客户端按自己支持的字段选：
//   - group_points_*  旧口径：四个时长档，积分，÷10 当元。老客户端只认这组；
//   - plans           新口径：member_plan 表，一条一个套餐，价格单位「分」。
//
// 新客户端读 plans，空了回落旧字段；老客户端忽略 plans 即可。
//
// plans 里带真实套餐 id：下单要用它，不能再拿数组下标当 id——
// 后台把某一档下架后下标会整体前移，充值的就会是另一个套餐。
type MemberGroupResp struct {
	GroupID          int              `json:"group_id"`
	GroupName        string           `json:"group_name"`
	GroupStatus      int              `json:"group_status"`
	GroupPointsDay   int              `json:"group_points_day"`
	GroupPointsWeek  int              `json:"group_points_week"`
	GroupPointsMonth int              `json:"group_points_month"`
	GroupPointsYear  int              `json:"group_points_year"`
	Plans            []MemberPlanResp `json:"plans"`
}

// MemberPlanResp 是一个会员套餐。
//
// PriceCents 单位是「分」：3000 = 30.00 元。服务端不做 ÷10 这类隐式换算，
// 显示口径交给客户端。
//
// PointsPrice 是同一档套餐的积分价，单位是积分（整数）。0 表示这档只能现金买，
// 客户端不要把它画成「0 积分兑换」——积分兑换走 v1.user/group，参数是 plan_id。
type MemberPlanResp struct {
	PlanID      int     `json:"plan_id"`
	Title       string  `json:"title"`
	Period      string  `json:"period"`
	Days        int     `json:"days"`
	PriceYuan   float64 `json:"price_yuan"`
	PointsPrice int     `json:"points_price"`
}

// GroupUpgradeResp —— POST /icciu_api.php/v1.user/group（会员兑换 / 升级）
type GroupUpgradeResp struct {
	Msg string `json:"msg"`
}

// UploadFileResp —— POST v1.upload/user、v1.upload/withdraw
//
// 客户端两个上传都按 `data.file` 读站内相对路径；出 `avatar` 之类的别名
// 会拿到空串，客户端把空串当上传失败。
type UploadFileResp struct {
	File string `json:"file"`
}

// DeviceLoginResp —— POST /icciu_api.php/v1.auth/deviceLogin
//
// 客户端把 `data.token` 落盘（重装恢复时服务端会换发新 token），
// 空 token 表示"沿用本地那份"，所以这个字段必须在，且不能是对象。
type DeviceLoginResp struct {
	Token string `json:"token"`
}
