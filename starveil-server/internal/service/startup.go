package service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/home"
)

// StartupPayload 按客户端 StartupDto 的字段名组装启动配置。
//
// 为什么不能直接下发 setting 原始 map：客户端是按字段名反序列化的，
// 缺字段会走各自默认值，字段名不对（例如后台叫 app_force_login、客户端读 force_login）
// 就永远读不到。这里做一次显式映射，缺什么一眼能看出来。
func (s *HomeService) StartupPayload(ctx context.Context) (map[string]any, error) {
	raw, err := s.repo.Settings(ctx)
	if err != nil {
		return nil, err
	}
	get := func(k, def string) string {
		if v, ok := raw[k]; ok && v != "" {
			return v
		}
		return def
	}
	num := func(k string, def int) int {
		v, err := strconv.Atoi(strings.TrimSpace(raw[k]))
		if err != nil {
			return def
		}
		return v
	}

	loginModes := jsonList(get("login_modes", `["device","password"]`))
	registerModes := jsonList(get("register_modes", `["account"]`))
	homeModules := jsonList(get("home_modules", `[]`))
	searchHot := jsonList(get("search_hot", `[]`))
	bottomTabs := jsonObjects(get("bottom_tabs", `[]`))
	shortplayTypes := splitIDs(get("shortplay_type_id", ""))

	out := startupScalars(get, num)
	out["login_modes"] = loginModes
	out["register_modes"] = registerModes
	out["search_hot"] = searchHot
	out["home_modules"] = homeModules
	out["bottom_tabs"] = bottomTabs
	out["shortplay_type_id"] = firstID(shortplayTypes)
	out["shortplay_search_type_id"] = num("shortplay_search_type_id", 0)
	// 新片预告分类：0 表示没配。**只给 Web**——客户端没有对应模块，
	// home_modules 里的 trailer 会在 Android 的 HomeModule 映射层被丢弃，
	// 下发的 id 客户端不读，保留它是为了让 Web 与后台共用同一个 startup。
	// 这个分类在片库里是隐藏的，只有显式带 type 才拿得到（见 handlers/vod.go）。
	out["filter_type_ids"] = splitIDs(get("filter_type_id", ""))
	/*
	 * 短剧三份分类数据。
	 *
	 * 客户端要三样东西，之前后端全下发空数组，短剧页的顶部 tab 和分类树都退回了
	 * 内置常量——后台怎么配都不生效：
	 *   shortplay_types      全量短剧分类（基础 → 短剧分类 id，可填 21,22,23）
	 *   shortplay_tabs       顶部横滑分类条（基础 → 短剧顶部 tab 分类 id），3–6 个
	 *   shortplay_categories 两级分类树，客户端据此做父子联动
	 */
	spTypes, spTabs, spTree := s.shortplayCategories(ctx, get, shortplayTypes)
	out["shortplay_types"] = spTypes
	out["shortplay_tabs"] = spTabs
	out["shortplay_categories"] = spTree
	out["payments"] = s.payments(ctx)
	return out, nil
}

/*
 * shortplayCategories 组装客户端要的三份短剧分类数据。
 *
 * 配置来源与语义（键名由后台「基础」分组维护）：
 *   shortplay_type_id        全量短剧分类 id，逗号串；单值时客户端仍读短剧 tab 的兜底
 *   shortplay_tab_type_ids   顶部横滑条，只放 3–6 个；留空则客户端退回全量
 *
 * 空配置一律回空数组而不是报错：短剧页是首页之外最重要的入口，
 * 一个分类没配不该让整个启动配置失败——客户端有空数组的兜底逻辑。
 */
func (s *HomeService) shortplayCategories(
	ctx context.Context,
	get func(string, string) string,
	fallbackIDs []int,
) (types, tabs, tree []map[string]any) {
	cats, err := s.repo.HomeCategories(ctx)
	if err != nil || len(cats) == 0 {
		return []map[string]any{}, []map[string]any{}, []map[string]any{}
	}
	byID := make(map[int]home.CategoryNode, len(cats))
	for _, c := range cats {
		byID[c.ID] = c
	}

	pick := func(ids []int) []map[string]any {
		out := make([]map[string]any, 0, len(ids))
		for _, id := range ids {
			if c, ok := byID[id]; ok {
				out = append(out, map[string]any{"type_id": c.ID, "type_name": c.Name})
			}
		}
		return out
	}

	/*
	 * 分类树：一级是 parent_id=0，children 是它的直接子级。
	 * 只做两层——客户端的 ShortPlayCategoryDto 也只有一层 children，
	 * 更深的层级在 macCMS 里本来就不存在。
	 */
	children := make(map[int][]map[string]any, len(cats))
	for _, c := range cats {
		if c.ParentID == 0 {
			continue
		}
		children[c.ParentID] = append(children[c.ParentID], map[string]any{"id": c.ID, "name": c.Name, "children": []map[string]any{}})
	}

	// 只认后台真正维护的那个键（singular）：`shortplay_type_id`，多个用逗号分隔。
	// 之前还读过一个复数键 `shortplay_type_ids`，后台没有任何地方写它——
	// 同一个语义两个键名、其中一个永远为空，排查时会白找一轮。
	configured := fallbackIDs
	types = pick(configured)
	tabs = pick(splitIDs(get("shortplay_tab_type_ids", "")))

	/*
	 * 树只按配置来，不给"全站兜底"。
	 *
	 * 曾经这里无条件返回所有一级分类（电影/剧集/动漫…），于是短剧分类页列出全站分类，
	 * 点进任意一部都跳竖屏播放器——表现就是"没配短剧，所有分类却都归到短剧页"。
	 * 没配就是没配：回空树，客户端显示"后台还没配短剧分类"，运营一眼能看出是配置缺失。
	 */
	roots := make([]map[string]any, 0, len(configured))
	for _, id := range configured {
		c, ok := byID[id]
		if !ok {
			continue
		}
		node := map[string]any{"id": c.ID, "name": c.Name, "children": []map[string]any{}}
		if kids, ok := children[c.ID]; ok {
			node["children"] = kids
		}
		roots = append(roots, node)
	}
	return types, tabs, roots
}

// payments 下发可用支付渠道（客户端据此渲染充值页）。
func (s *HomeService) payments(ctx context.Context) []map[string]any {
	channels, err := s.repo.PayChannels(ctx)
	if err != nil || len(channels) == 0 {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(channels))
	for _, c := range channels {
		out = append(out, map[string]any{
			"payment": c["code"], "name": c["name"], "icon": c["icon"], "status": 1,
		})
	}
	return out
}

func jsonList(raw string) []string {
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
	}
	return out
}

// jsonObjects 解析"对象数组"配置（`bottom_tabs` 是 [{id,label,icon,mode,...}]）。
//
// 与 [jsonList] 分开：jsonList 只认 []string，把对象数组喂给它会被静默解成空数组——
// 后果是后台配好的底部 dock 永远到不了客户端，客户端只好退回内置底栏，
// 而服务端既不报错也不打日志。类型不匹配就出空数组，让调用方按"没配"处理。
func jsonObjects(raw string) []map[string]any {
	var out []map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []map[string]any{}
	}
	return out
}

func splitIDs(raw string) []int {
	parts := strings.Split(raw, ",")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		if v, err := strconv.Atoi(strings.TrimSpace(p)); err == nil && v > 0 {
			out = append(out, v)
		}
	}
	return out
}

func firstID(ids []int) int {
	if len(ids) == 0 {
		return 0
	}
	return ids[0]
}

// startupScalars 装配标量与广告位（列表、支付渠道由 StartupPayload 另合并）。
func startupScalars(get func(string, string) string, num func(string, int) int) map[string]any {
	out := startupFlags(get, num)
	out["ads"] = startupAds(get, num)
	return out
}

// startupFlags 组装标量开关与文案；键名与客户端 StartupDto 一一对应，改名等于改协议。
// app_detail_autoplay 只对 Web 与 Android 生效；iOS 详情页与播放器分离，进入详情不自动播放。
func startupFlags(get func(string, string) string, num func(string, int) int) map[string]any {
	return map[string]any{
		// 站点名：App 不读，Web/分享页用（与 v1.main/site 同源）。
		"name":                    get("site_name", ""),
		"app_theme_ui":            get("app_theme_ui", "1"),
		"ui_home_data":            get("ui_home_data", "3"),
		"ui_home_topbg":           get("ui_home_topbg", "0"),
		"app_ui_home_small_icons": get("app_ui_home_small_icons", "1"),
		"app_play_recommend":      get("app_play_recommend", "1"),
		"app_detail_autoplay":     get("app_detail_autoplay", "1"),
		"member_enabled":          get("member_enabled", "1"),
		"force_login":             get("app_force_login", "0"),
		"push_enabled":            get("push_enabled", "0"),
		"login_default":           get("login_default", "device"),
		"device_recovery":         get("device_recovery", "1"),
		"agreement_url":           get("agreement_url", ""),
		"privacy_url":             get("privacy_url", ""),
		"agreement_content":       get("agreement_content", ""),
		"privacy_content":         get("privacy_content", ""),
		"bottom_tab_icons":        num("bottom_tab_icons", 1),
		"shortplay_types":         []any{},
		"shortplay_tabs":          []any{},
		"shortplay_categories":    []any{},
		/*
		 * 详情页三个区块开关。
		 *
		 * 客户端 DetailSectionsDto 按这个对象反序列化，之前后端从来没下发过，
		 * 于是后台「详情页 → 推荐/评分/评论」三个开关填了也没有任何效果
		 * （客户端拿不到对象就走默认值 1 = 全显示）。
		 */
		"detail_sections": map[string]any{
			"recommend": num("detail_recommend", 1),
			"score":     num("detail_score", 1),
			"comment":   num("detail_comment", 1),
		},
	}
}

// startupAds 组装 ads 对象（自建广告位）。
//
// 客户端 StartupAdsDto 用 `status == 1 && (description 或 image 非空)` 判定是否展示，
// 所以位 id 可以留空、只填图片或 HTML 也能生效。之前新后端完全没有这个对象，
// 运营在后台配了开屏/贴片也不会有任何效果。
func startupAds(get func(string, string) string, num func(string, int) int) map[string]any {
	// 广告总开关：关掉后所有广告位 status=0，客户端一律不展示
	on := num("ad_enabled", 1) == 1
	/*
	 * 激励视频地址不在这里组装：它有两个来源（上传 / 外链），判定必须与
	 * `v1.ad/session` 共用 handlers 里的 `adRewardVideoFrom`。startup handler
	 * 在 DTO 组装完后再覆盖这一个字段，这里只负责其余广告位。
	 */
	return map[string]any{
		"sdk_startup": adSlot(on, get("ad_slot_splash", ""), get("ad_splash_image", ""),
			get("ad_splash_title", ""), "", get("ad_splash_url", ""),
			num("ad_splash_seconds", 0), 0),
		"sdk_informationflow": adSlot(on, get("ad_slot_feed", ""), get("ad_feed_image", ""),
			get("ad_feed_title", ""), get("ad_feed_subtitle", ""), get("ad_feed_url", ""),
			num("ad_feed_seconds", 0), num("ad_feed_interval", 0)),
		"player_pause": adSlot(on, get("ad_slot_pause", ""), get("ad_pause_image", ""),
			get("ad_pause_title", ""), "", get("ad_pause_url", ""),
			num("ad_pause_seconds", 0), 0),
		"sdk_banner": adSlot(on, get("ad_slot_banner", ""), get("ad_banner_image", ""),
			get("ad_banner_title", ""), "", get("ad_banner_url", ""), 0, 0),
		"sdk_excitation": adSlot(on, get("ad_slot_reward", ""), get("ad_reward_image", ""),
			get("ad_reward_title", ""), "", get("ad_reward_url", ""),
			num("ad_reward_seconds", 0), 0),
		"ad_platform":     get("ad_platform", "noop"),
		"ad_consent_text": get("ad_consent_text", ""),
		"tradplus": map[string]any{
			"app_id": get("tradplus_app_id", ""),
			"splash": get("tradplus_splash", ""),
			"reward": get("tradplus_reward", ""),
			"feed":   get("tradplus_feed", ""),
			"pause":  get("tradplus_pause", ""),
			"banner": get("tradplus_banner", ""),
		},
	}
}

// adSlot 组装一个客户端 AdSlotDto。
//
// status 跟广告总开关走；description/image 任一非空客户端才真的展示，
// 所以这里不做"填了才下发"的裁剪——留空交给客户端判定更直观。
// url 是点击落地页，客户端只做外跳；subtitle 目前只有信息流位使用。
func adSlot(
	enabled bool, id, image, title, subtitle, url string, seconds, interval int,
) map[string]any {
	status := 0
	if enabled {
		status = 1
	}
	return map[string]any{
		"status":      status,
		"description": id,
		"image":       image,
		"url":         url,
		"title":       title,
		"subtitle":    subtitle,
		"seconds":     seconds,
		"interval":    interval,
	}
}
