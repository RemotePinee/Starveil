package dto

// 首页域：启动配置、轮播、专区、快捷入口、三个固定卡片位、每日推荐、消息中心、在线更新。
// 全部对齐客户端 StartupDto / HomeContentDto / MessageDto。

// SiteResp —— GET /api/v1.main/site
//
// 站点公开信息，给 Web 端与分享页用：与后台「站点信息（Web）」一一对应。
// App 不读这些字段（App 的标题/Logo 在包内），所以不塞进 startup 以免旧客户端多收无关键。
type SiteResp struct {
	Name                  string `json:"name"`
	URL                   string `json:"url"`
	Logo                  string `json:"logo"`
	ICP                   string `json:"icp"`
	Keywords              string `json:"keywords"`
	Description           string `json:"description"`
	AppDownloadAndroidURL string `json:"app_download_android_url"`
	AppDownloadIosURL     string `json:"app_download_ios_url"`
}

// StartupResp —— GET /api/v1.main/startup
//
// 客户端 StartupDto 是**扁平对象**（配置项直接在 data 顶层），不是 `{list:[...]}`。
// 开关类字段在客户端声明成 JsonPrimitive，数字与字符串都收；这里统一出 "1"/"0"，
// 与旧后台 settings 的存法一致，也免得 UI 侧为两种类型各写一次判断。
//
// 其中 trailer_type_id 是 Web 专用：客户端不实现「新片预告」模块，
// home_modules 里的 trailer 会在 Kotlin 的 HomeModule 映射层被丢弃。
// 字段仍然下发，是为了让 Web 与后台共用同一个 startup 响应。
//
// app_detail_autoplay 只对 Web 与 Android 生效：iOS 详情页与播放器分离，进入详情不自动播放。
type StartupResp struct {
	// Name 是后台「站点信息（Web）」里的站点名。App 不读，Web 与分享页用它做标题。
	Name                  string                  `json:"name"`
	AppThemeUI            string                  `json:"app_theme_ui"`
	AppBannerStyle        string                  `json:"app_banner_style"`
	AppUITabFun           string                  `json:"app_ui_tab_fun"`
	UIHomeData            string                  `json:"ui_home_data"`
	UIHomeTopBg           string                  `json:"ui_home_topbg"`
	AppUIHomeSmallIcon    string                  `json:"app_ui_home_small_icons"`
	AppPlayRecommend      string                  `json:"app_play_recommend"`
	AppDetailAutoplay     string                  `json:"app_detail_autoplay"`
	MemberEnabled         string                  `json:"member_enabled"`
	PushEnabled           string                  `json:"push_enabled"`
	ForceLogin            string                  `json:"force_login"`
	LoginModes            []string                `json:"login_modes"`
	RegisterModes         []string                `json:"register_modes"`
	LoginDefault          string                  `json:"login_default"`
	DeviceRecovery        string                  `json:"device_recovery"`
	AgreementURL          string                  `json:"agreement_url"`
	PrivacyURL            string                  `json:"privacy_url"`
	AgreementContent      string                  `json:"agreement_content"`
	PrivacyContent        string                  `json:"privacy_content"`
	SearchHot             []string                `json:"search_hot"`
	HomeModules           []string                `json:"home_modules"`
	ShortplayTypeID       int                     `json:"shortplay_type_id"`
	FilterTypeIDs         []int                   `json:"filter_type_ids,omitempty"`
	ShortplaySearchTypeID int                     `json:"shortplay_search_type_id"`
	ShortplayTypes        []ShortPlayTypeResp     `json:"shortplay_types"`
	ShortplayTabs         []ShortPlayTypeResp     `json:"shortplay_tabs"`
	ShortplayCategories   []ShortPlayCategoryResp `json:"shortplay_categories"`
	BottomTabs            []BottomTabResp         `json:"bottom_tabs"`
	BottomTabIcons        string                  `json:"bottom_tab_icons"`
	Payments              []PaymentResp           `json:"payments"`
	Ads                   *AdsResp                `json:"ads"`
	DetailSections        *DetailSectionsResp     `json:"detail_sections"`
}

// ShortPlayTypeResp 是短剧分类项（`shortplay_types` / `shortplay_tabs`）。
type ShortPlayTypeResp struct {
	TypeID   int    `json:"type_id"`
	TypeName string `json:"type_name"`
}

// ShortPlayCategoryResp 是短剧分类树节点；字段名用 id/name 而不是 type_id/type_name，
// 这是客户端新增结构自己的口径，不背 shortplay_types 的历史包袱。
type ShortPlayCategoryResp struct {
	ID       int                     `json:"id"`
	Name     string                  `json:"name"`
	Children []ShortPlayCategoryResp `json:"children"`
}

// BottomTabResp 是底栏菜单项。
type BottomTabResp struct {
	ID      string `json:"id"`
	Label   string `json:"label"`
	Icon    string `json:"icon"`
	Visible bool   `json:"visible"`
	Order   int    `json:"order"`
	Mode    string `json:"mode"`
}

// PaymentResp 是支付方式；`payment` 是渠道码，下单时原样回传。
type PaymentResp struct {
	Payment string `json:"payment"`
	Name    string `json:"name"`
	// Icon 是渠道图标 URL（图库/外链）；空表示客户端用内置图标。
	Icon   string `json:"icon"`
	Status int    `json:"status"`
}

// DetailSectionsResp 是详情页三个区块开关（1 显示 / 0 隐藏）。
type DetailSectionsResp struct {
	Recommend int `json:"recommend"`
	Score     int `json:"score"`
	Comment   int `json:"comment"`
}

// AdsResp 是广告位总表。服务端目前只填开屏/信息流/暂停/横幅/激励五类，
// 其余键保持空对象：客户端按 `status == 1 && (description 或 image 非空)` 判定，
// 空对象等于"这个位没配"，比缺字段更好排查。
type AdsResp struct {
	ApplicationID  *AdSlotResp   `json:"application_id"`
	Splash         *AdSlotResp   `json:"sdk_startup"`
	StartupHTML    *AdSlotResp   `json:"startup_adv"`
	Banner         *AdSlotResp   `json:"sdk_banner"`
	Feed           *AdSlotResp   `json:"sdk_informationflow"`
	Excitation     *AdSlotResp   `json:"sdk_excitation"`
	NewReward      *AdSlotResp   `json:"sdk_nreward"`
	PlayerPause    *AdSlotResp   `json:"player_pause"`
	DefineAccount  *AdSlotResp   `json:"define_account"`
	XunfeiAppID    *AdSlotResp   `json:"xunfei_appid"`
	HomeLogo       *AdSlotResp   `json:"home_logo"`
	HomeBackground *AdSlotResp   `json:"home_backg"`
	AdPlatform     string        `json:"ad_platform"`
	TradPlus       *TradPlusResp `json:"tradplus"`
	AdConsentText  string        `json:"ad_consent_text"`
	RewardVideoURL string        `json:"ad_reward_video"`
}

// AdSlotResp 是一个广告位；`description` 是平台位 ID，`image`/`url`/`title` 是直投资材。
type AdSlotResp struct {
	ID          int    `json:"id"`
	TypeName    string `json:"typename"`
	Status      int    `json:"status"`
	Sort        int    `json:"sort"`
	Tag         string `json:"tag"`
	Description string `json:"description"`
	Image       string `json:"image"`
	URL         string `json:"url"`
	Title       string `json:"title"`
	Subtitle    string `json:"subtitle"`
	Interval    int    `json:"interval"`
	Seconds     int    `json:"seconds"`
}

// TradPlusResp 是聚合平台凭证与位 ID。
type TradPlusResp struct {
	AppID  string `json:"app_id"`
	Splash string `json:"splash"`
	Reward string `json:"reward"`
	Feed   string `json:"feed"`
	Pause  string `json:"pause"`
	Banner string `json:"banner"`
}

// BannerListResp —— GET /api/v1.main/banner
type BannerListResp struct {
	List []BannerResp `json:"list"`
}

// BannerResp 是一条轮播。
type BannerResp struct {
	ID       int    `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Pic      string `json:"pic"`
	VodID    int    `json:"vod_id"`
	URL      string `json:"url"`
	Style    string `json:"style"`
}

// BlockListResp —— GET /api/v1.main/category
type BlockListResp struct {
	List []BlockResp `json:"list"`
}

// BlockResp 是首页一个横向专区。
type BlockResp struct {
	ID       int       `json:"id"`
	Title    string    `json:"title"`
	Subtitle string    `json:"subtitle"`
	Layout   string    `json:"layout"`
	Vods     []VodItem `json:"vods"`
}

// LinkListResp —— GET /api/v1.main/links
type LinkListResp struct {
	List []LinkResp `json:"list"`
}

// LinkResp 是快捷入口；`bg` 是完整图地址，旧 `icon` 字段客户端已经忽略。
type LinkResp struct {
	Title      string `json:"title"`
	Subtitle   string `json:"subtitle"`
	Bg         string `json:"bg"`
	TargetType string `json:"target_type"`
	TargetID   int    `json:"target_id"`
	URL        string `json:"url"`
}

// SpotlightResp —— GET /api/v1.main/{featured,hot,guess}
//
// 三个卡片位同构，客户端共用一个 DTO；标题原样透传（含空串），
// 回退文案由 UI 按位置决定，服务端不替它选。
type SpotlightResp struct {
	Title    string    `json:"title"`
	Subtitle string    `json:"subtitle"`
	Vods     []VodItem `json:"vods"`
	// Mode 仅预告位使用：matting=素材已抠图（前端只做羽化），plain=没有透明素材。
	// 其它卡片位不带这个字段（omitempty），客户端不需要区分。
	Mode string `json:"mode,omitempty"`
	// Cutouts 是 vod_id → 透明主视觉 URL。前端拿它按 id 覆盖到列表上，
	// 不去改 v1.vod 的通用响应（那里不该知道"预告"这个概念）。
	Cutouts map[string]string `json:"cutouts,omitempty"`
	// Picks 是运营勾选上首页的 vod_id，顺序即展示顺序。
	// 空数组表示没挑过——前端此时整块不渲染，不回退到"整个分类"。
	Picks []int `json:"picks,omitempty"`
}

// PushResp —— GET /api/v1.main/push，只有未读条数。
type PushResp struct {
	Count int `json:"count"`
}

// MessageListResp —— GET /api/v1.main/messages
//
// 与通用分页壳不同：客户端多读 `unread`（铃铛红点），所以单独成型。
type MessageListResp struct {
	List   []MessageResp `json:"list"`
	Total  int           `json:"total"`
	Unread int           `json:"unread"`
}

// MessageResp 是一条公告 / 推送。`kind` 与 `template` 决定 UI 样式，`force` 表示必须弹出。
type MessageResp struct {
	ID          int    `json:"id"`
	Kind        string `json:"kind"`
	Template    string `json:"template"`
	Title       string `json:"title"`
	Content     string `json:"content"`
	Cover       string `json:"cover"`
	Icon        string `json:"icon"`
	Badge       string `json:"badge"`
	CTA         string `json:"cta"`
	ActionType  string `json:"action_type"`
	ActionValue string `json:"action_value"`
	CreatedAt   int64  `json:"created_at"`
	Read        bool   `json:"read"`
	Force       bool   `json:"force"`
}

// VersionResp —— GET /api/v1.main/version
//
// `code` 是 build 号（与客户端 VERSION_CODE 比大小），0 表示后端没配版本。
type VersionResp struct {
	Code        int    `json:"code"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	SHA256      string `json:"sha256"`
	Force       bool   `json:"force"`
	Changelog   string `json:"changelog"`
	InstallMode string `json:"install_mode,omitempty"`
	SourceURL   string `json:"source_url,omitempty"`
}
