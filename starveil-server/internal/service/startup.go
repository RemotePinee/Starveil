package service

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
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
	bottomTabs := jsonList(get("bottom_tabs", `[]`))
	shortplayTypes := splitIDs(get("shortplay_type_id", ""))

	out := startupScalars(get, num)
	out["login_modes"] = loginModes
	out["register_modes"] = registerModes
	out["search_hot"] = searchHot
	out["home_modules"] = homeModules
	out["bottom_tabs"] = bottomTabs
	out["shortplay_type_id"] = firstID(shortplayTypes)
	out["shortplay_search_type_id"] = num("shortplay_search_type_id", 0)
	out["payments"] = s.payments(ctx)
	return out, nil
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
			"payment": c["code"], "name": c["name"], "status": 1,
		})
	}
	return out
}

func boolString(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func jsonList(raw string) []string {
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return []string{}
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

// startupScalars 组装标量配置（与列表、支付渠道分开，避免单函数过长）。
func startupScalars(get func(string, string) string, num func(string, int) int) map[string]any {
	return map[string]any{
		"code": "0", "name": get("site_name", ""), "status": "1",
		"app_theme_ui":            get("app_theme_ui", "1"),
		"app_banner_style":        get("app_banner_style", "1"),
		"app_ui_tab_fun":          get("app_ui_tab_fun", "0"),
		"app_cc_fd_jc":            get("app_cc_fd_jc", "1"),
		"ui_home_data":            get("ui_home_data", "3"),
		"ui_home_topbg":           get("ui_home_topbg", "0"),
		"app_ui_home_small_icons": get("app_ui_home_small_icons", "1"),
		"app_home_ads":            get("app_home_ads", "0"),
		"vip_close_ad":            get("vip_close_ad", "0"),
		"app_play_recommend":      get("app_play_recommend", "1"),
		"app_detail_autoplay":     get("app_detail_autoplay", "1"),
		"app_user_adurl":          get("app_user_adurl", ""),
		"member_enabled":          get("member_enabled", "1"),
		"vip_purchase":            boolString(num("member_enabled", 1) == 1),
		"force_login":             get("app_force_login", "0"),
		"push_enabled":            get("push_enabled", "0"),
		"online_recharge":         get("online_recharge", "1"),
		"login_default":           get("login_default", "device"),
		"device_recovery":         get("device_recovery", "1"),
		"agreement_url":           get("agreement_url", ""),
		"privacy_url":             get("privacy_url", ""),
		"banner_style":            get("banner_style", "1"),
		"banner_limit":            num("banner_limit", 6),
		"bottom_tab_icons":        num("bottom_tab_icons", 1),
		"shortplay_types":         []any{},
		"shortplay_tabs":          []any{},
		"shortplay_categories":    []any{},
	}
}
