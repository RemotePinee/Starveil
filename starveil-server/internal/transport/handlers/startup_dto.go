package handlers

import (
	"net/http"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

// 启动配置映射：service.StartupPayload 已经把后台 settings 的键名翻成客户端字段名，
// 但它是 map[string]any（值可能是 string / int / []string / 嵌套 map），
// 而客户端 StartupDto 是强类型扁平对象。这一层负责把 any 收成契约类型，
// 顺手补齐 service 还没产出的列表字段（出空数组，而不是 null）。

func toStartupDTO(m map[string]any) dto.StartupResp {
	out := startupDisplay(m)
	startupAccess(&out, m)
	out.Payments = toPaymentDTOs(m["payments"])
	out.Ads = toAdsDTO(m["ads"])
	/*
	 * bottom_tabs 是后台「首页装修 → 底部 dock」写入的对象数组
	 * （[{id,label,icon,mode,visible,order}]）。这里曾经把它固定成空数组，
	 * 理由是"service 只解析出逗号串"——那是更早的实现，后来 service 已经按对象解析，
	 * 而这一行没跟着改，结果后台怎么改底部菜单客户端都还是内置底栏。
	 */
	out.BottomTabs = toBottomTabs(m["bottom_tabs"])
	/*
	 * 短剧三份分类数据与详情页三个开关。
	 *
	 * 这里之前把 service 算好的值覆盖成空数组，等于把上游刚拼好的数据扔掉——
	 * 后台「短剧分类 id / 顶部 tab / 详情页开关」全部填了也不生效。
	 */
	out.ShortplayTypes = toShortPlayTypes(m["shortplay_types"])
	out.ShortplayTabs = toShortPlayTypes(m["shortplay_tabs"])
	out.ShortplayCategories = toShortPlayCategories(m["shortplay_categories"])
	out.DetailSections = toDetailSections(m["detail_sections"])
	return out
}

// toBottomTabs 把后台 bottom_tabs（对象数组）转成契约类型。
//
// 字段缺失时按"没配"给默认：可见（visible 只有当值是 0/false 才隐藏）、
// 顺序取 order 原值（后台保存时已按栏位写入），其余空串交给客户端的兜底逻辑。
func toBottomTabs(v any) []dto.BottomTabResp {
	list, ok := v.([]map[string]any)
	if !ok {
		return []dto.BottomTabResp{}
	}
	out := make([]dto.BottomTabResp, 0, len(list))
	for _, t := range list {
		out = append(out, dto.BottomTabResp{
			ID:      anyString(t["id"]),
			Label:   anyString(t["label"]),
			Icon:    anyString(t["icon"]),
			Visible: anyString(t["visible"]) != "0",
			Order:   anyInt(t["order"]),
			Mode:    anyString(t["mode"]),
		})
	}
	return out
}

// toShortPlayTypes 把 service 组装的 [{type_id,type_name}] 转成 DTO。
func toShortPlayTypes(v any) []dto.ShortPlayTypeResp {
	list, ok := v.([]map[string]any)
	if !ok {
		return []dto.ShortPlayTypeResp{}
	}
	out := make([]dto.ShortPlayTypeResp, 0, len(list))
	for _, item := range list {
		out = append(out, dto.ShortPlayTypeResp{
			TypeID:   anyInt(item["type_id"]),
			TypeName: anyString(item["type_name"]),
		})
	}
	return out
}

// toShortPlayCategories 把两级分类树转成 DTO（children 只做一层，与客户端一致）。
func toShortPlayCategories(v any) []dto.ShortPlayCategoryResp {
	list, ok := v.([]map[string]any)
	if !ok {
		return []dto.ShortPlayCategoryResp{}
	}
	out := make([]dto.ShortPlayCategoryResp, 0, len(list))
	for _, item := range list {
		node := dto.ShortPlayCategoryResp{
			ID:   anyInt(item["id"]),
			Name: anyString(item["name"]),
		}
		if kids, ok := item["children"].([]map[string]any); ok {
			node.Children = toShortPlayCategories(kids)
		}
		out = append(out, node)
	}
	return out
}

// toDetailSections 转详情页三个开关；service 没给就返回 nil，
// 客户端拿 nil 走默认值（三个都显示），与它自己的注释一致。
func toDetailSections(v any) *dto.DetailSectionsResp {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return &dto.DetailSectionsResp{
		Recommend: anyInt(m["recommend"]),
		Score:     anyInt(m["score"]),
		Comment:   anyInt(m["comment"]),
	}
}

// startupDisplay 填展示与皮肤类字段（后台键名与客户端字段名不同的都在这里）。
func startupDisplay(m map[string]any) dto.StartupResp {
	return dto.StartupResp{
		Name:               anyString(m["name"]),
		AppThemeUI:         anyString(m["app_theme_ui"]),
		AppBannerStyle:     anyString(m["app_banner_style"]),
		AppUITabFun:        anyString(m["app_ui_tab_fun"]),
		UIHomeData:         anyString(m["ui_home_data"]),
		UIHomeTopBg:        anyString(m["ui_home_topbg"]),
		AppUIHomeSmallIcon: anyString(m["app_ui_home_small_icons"]),
		AppPlayRecommend:   anyString(m["app_play_recommend"]),
		AppDetailAutoplay:  anyString(m["app_detail_autoplay"]),
		AgreementURL:       anyString(m["agreement_url"]),
		PrivacyURL:         anyString(m["privacy_url"]),
		AgreementContent:   anyString(m["agreement_content"]),
		PrivacyContent:     anyString(m["privacy_content"]),
		LoginDefault:       anyString(m["login_default"]),
		BottomTabIcons:     anyString(m["bottom_tab_icons"]),
	}
}

// startupAccess 填开关、登录方式与短剧分类这类"业务语义"字段。
func startupAccess(out *dto.StartupResp, m map[string]any) {
	out.MemberEnabled = anyString(m["member_enabled"])
	out.PushEnabled = anyString(m["push_enabled"])
	out.ForceLogin = anyString(m["force_login"])
	out.DeviceRecovery = anyString(m["device_recovery"])
	out.LoginModes = toStrings(m["login_modes"])
	out.RegisterModes = toStrings(m["register_modes"])
	out.SearchHot = toStrings(m["search_hot"])
	out.HomeModules = toStrings(m["home_modules"])
	out.ShortplayTypeID = anyInt(m["shortplay_type_id"])
	out.FilterTypeIDs = toInts(m["filter_type_ids"])
	out.ShortplaySearchTypeID = anyInt(m["shortplay_search_type_id"])
}

// toStrings 把 JSON 解出来的数组转成 []string；缺失或类型不符出空数组。
func toStrings(v any) []string {
	list, ok := v.([]string)
	if !ok {
		return []string{}
	}
	return list
}

// toInts 把 JSON 解出来的数组转成 []int；缺失或类型不符出空数组。
//
// 过滤分类用逗号串存 setting（`"37,38"`），service 已经解析成 []int 下发，
// 这里只做类型收窄。元素不是数字时跳过，不整条丢弃——一个脏 id 不该让
// 其余过滤项一起失效。
func toInts(v any) []int {
	list, ok := v.([]int)
	if !ok {
		return []int{}
	}
	return list
}

// toPaymentDTOs 把 service 的渠道表转成客户端 PaymentDto。
func toPaymentDTOs(v any) []dto.PaymentResp {
	list, ok := v.([]map[string]any)
	if !ok {
		return []dto.PaymentResp{}
	}
	out := make([]dto.PaymentResp, 0, len(list))
	for _, c := range list {
		out = append(out, dto.PaymentResp{
			Payment: anyString(c["payment"]),
			Name:    anyString(c["name"]),
			Icon:    anyString(c["icon"]),
			Status:  anyInt(c["status"]),
		})
	}
	return out
}

// absolutizePaymentIcons 把支付渠道的站内相对图标补成绝对地址。
//
// 后台图库上传返回的是 `/uploads/202611/x.png`（相对应用根），客户端拿它直接喂图片
// 加载器只会失败；而后台又允许直接填外链，所以只补以 `/` 开头的那一类。
// 补在这里而不是客户端：客户端有多个图片加载入口，漏一处就是"图标不显示"。
func absolutizePaymentIcons(r *http.Request, list []dto.PaymentResp) {
	if r == nil || len(list) == 0 {
		return
	}
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	prefix := scheme + "://" + r.Host
	for i := range list {
		if strings.HasPrefix(list[i].Icon, "/") {
			list[i].Icon = prefix + list[i].Icon
		}
	}
}

/*
 * absolutizeAdImages 把广告位的站内相对素材补成绝对地址。
 *
 * 后台「运营设置 → 广告」的图来自图库上传，库里存的是 `/uploads/202611/x.png`；
 * 客户端图片加载器只认完整 URL，拿相对路径必然加载失败——图不显示，激励位还会因为
 * "素材没就绪不扣秒"永远停在初始秒数。口径与支付渠道图标一致（absolutizePaymentIcons）：
 * 只补以 `/` 开头的那一类，外链原样保留。
 */
func absolutizeAdImages(r *http.Request, ads *dto.AdsResp) {
	if r == nil || ads == nil {
		return
	}
	scheme := "http"
	if isHTTPS(r) {
		scheme = "https"
	}
	prefix := scheme + "://" + r.Host
	slots := []*dto.AdSlotResp{ads.Splash, ads.Feed, ads.PlayerPause, ads.Banner, ads.Excitation}
	for _, slot := range slots {
		if slot != nil && strings.HasPrefix(slot.Image, "/") {
			slot.Image = prefix + slot.Image
		}
	}
}

// toAdsDTO 把 service 的广告位表转成客户端 AdsDto。
//
// 只填服务端真正产出的五个位；其余位保持 nil（JSON 出 null），
// 客户端按 `status == 1 && (description 或 image 非空)` 判定，null 等于"这个位没配"。
func toAdsDTO(v any) *dto.AdsResp {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return &dto.AdsResp{
		Splash:         toAdSlotDTO(m["sdk_startup"]),
		Feed:           toAdSlotDTO(m["sdk_informationflow"]),
		PlayerPause:    toAdSlotDTO(m["player_pause"]),
		Banner:         toAdSlotDTO(m["sdk_banner"]),
		Excitation:     toAdSlotDTO(m["sdk_excitation"]),
		AdPlatform:     anyString(m["ad_platform"]),
		TradPlus:       toTradPlusDTO(m["tradplus"]),
		AdConsentText:  anyString(m["ad_consent_text"]),
		RewardVideoURL: anyString(m["ad_reward_video"]),
	}
}

// toTradPlusDTO 转聚合平台凭证；后台没填时回 nil，客户端退化成直投。
func toTradPlusDTO(v any) *dto.TradPlusResp {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	out := &dto.TradPlusResp{
		AppID:  anyString(m["app_id"]),
		Splash: anyString(m["splash"]),
		Reward: anyString(m["reward"]),
		Feed:   anyString(m["feed"]),
		Pause:  anyString(m["pause"]),
		Banner: anyString(m["banner"]),
	}
	if out.AppID == "" && out.Splash == "" && out.Reward == "" &&
		out.Feed == "" && out.Pause == "" && out.Banner == "" {
		return nil
	}
	return out
}

// toAdSlotDTO 转单个广告位。
func toAdSlotDTO(v any) *dto.AdSlotResp {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return &dto.AdSlotResp{
		Status:      anyInt(m["status"]),
		Description: anyString(m["description"]),
		Image:       anyString(m["image"]),
		URL:         anyString(m["url"]),
		Title:       anyString(m["title"]),
		Subtitle:    anyString(m["subtitle"]),
		Seconds:     anyInt(m["seconds"]),
		Interval:    anyInt(m["interval"]),
	}
}
