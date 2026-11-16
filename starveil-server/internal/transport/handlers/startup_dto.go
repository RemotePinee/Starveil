package handlers

import (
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
	// service 把 bottom_tabs 解析成 []string（后台填的是逗号串），
	// 客户端要的是 {id,label,icon,...} 对象数组：拿不到对象就出空数组，
	// 客户端会用内置底栏，比下发一堆空 label 的项更好。
	out.BottomTabs = []dto.BottomTabResp{}
	out.ShortplayTypes = []dto.ShortPlayTypeResp{}
	out.ShortplayTabs = []dto.ShortPlayTypeResp{}
	out.ShortplayCategories = []dto.ShortPlayCategoryResp{}
	return out
}

// startupDisplay 填展示与皮肤类字段（后台键名与客户端字段名不同的都在这里）。
func startupDisplay(m map[string]any) dto.StartupResp {
	return dto.StartupResp{
		AppThemeUI:         anyString(m["app_theme_ui"]),
		AppBannerStyle:     anyString(m["app_banner_style"]),
		AppUITabFun:        anyString(m["app_ui_tab_fun"]),
		AppCCFdJc:          anyString(m["app_cc_fd_jc"]),
		UIHomeData:         anyString(m["ui_home_data"]),
		UIHomeTopBg:        anyString(m["ui_home_topbg"]),
		AppUIHomeSmallIcon: anyString(m["app_ui_home_small_icons"]),
		AppHomeAds:         anyString(m["app_home_ads"]),
		VipCloseAd:         anyString(m["vip_close_ad"]),
		AppPlayRecommend:   anyString(m["app_play_recommend"]),
		AppDetailAutoplay:  anyString(m["app_detail_autoplay"]),
		AppUserAdURL:       anyString(m["app_user_adurl"]),
		VipPurchase:        anyString(m["vip_purchase"]),
		OnlineRecharge:     anyString(m["online_recharge"]),
		AgreementURL:       anyString(m["agreement_url"]),
		PrivacyURL:         anyString(m["privacy_url"]),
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
			Status:  anyInt(c["status"]),
		})
	}
	return out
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
		Splash:      toAdSlotDTO(m["sdk_startup"]),
		Feed:        toAdSlotDTO(m["sdk_informationflow"]),
		PlayerPause: toAdSlotDTO(m["player_pause"]),
		Banner:      toAdSlotDTO(m["sdk_banner"]),
		Excitation:  toAdSlotDTO(m["sdk_excitation"]),
		AdPlatform:  anyString(m["ad_platform"]),
	}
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
		Title:       anyString(m["title"]),
		Seconds:     anyInt(m["seconds"]),
		Interval:    anyInt(m["interval"]),
	}
}
