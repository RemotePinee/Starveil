package service

import (
	"strconv"
	"strings"
	"testing"
)

// TestJSONObjectsKeepsObjectArrays 钉住 bottom_tabs 这类"对象数组"配置的解析。
//
// 之前这里用的是 jsonList（只认 []string）：后台写的是 [{id,label,...}]，
// 解析失败后静默返回空数组，于是底部 dock 的配置永远到不了客户端。
// 两条断言一起写，是因为真正的坑在于"两种解析器长得一样、错用不报错"。
func TestJSONObjectsKeepsObjectArrays(t *testing.T) {
	raw := `[{"id":"home","label":"首页","visible":true,"order":0}]`

	got := jsonObjects(raw)
	if len(got) != 1 || got[0]["id"] != "home" {
		t.Fatalf("jsonObjects 没解析出对象数组: %+v", got)
	}
	// 同一份输入喂给 jsonList 会静默变空——这就是要防的错用
	if flat := jsonList(raw); len(flat) != 0 {
		t.Fatalf("jsonList 不该接受对象数组，实际 %v", flat)
	}
}

// TestJSONObjectsFallsBackOnGarbage 非法 JSON 出空数组，不 panic、不返回 nil。
func TestJSONObjectsFallsBackOnGarbage(t *testing.T) {
	for _, raw := range []string{"", "not-json", `{"a":1}`} {
		if got := jsonObjects(raw); got == nil || len(got) != 0 {
			t.Fatalf("jsonObjects(%q) = %v，期望空切片", raw, got)
		}
	}
}

// settingsGetter 把 map 包成 startupAds 需要的两个取值函数。
func settingsGetter(settings map[string]string) (func(string, string) string, func(string, int) int) {
	get := func(k, def string) string {
		if v, ok := settings[k]; ok && v != "" {
			return v
		}
		return def
	}
	num := func(k string, def int) int {
		v, err := strconv.Atoi(strings.TrimSpace(settings[k]))
		if err != nil {
			return def
		}
		return v
	}
	return get, num
}

// slotOf 取某个广告位的字段，nil 时返回 nil 方便断言。
func slotOf(ads map[string]any, key string) map[string]any {
	m, _ := ads[key].(map[string]any)
	return m
}

// TestStartupAdsWiresEveryAdminField 钉住"后台广告页的每个输入都有出口"：
// 位 ID、图片、标题、副标题、点击地址、秒数、间隔、隐私文案、激励视频、TradPlus。
// 任何一个没接，运营在后台改完都看不到效果。
func TestStartupAdsWiresEveryAdminField(t *testing.T) {
	get, num := settingsGetter(map[string]string{
		"ad_enabled":      "1",
		"ad_platform":     "tradplus",
		"ad_consent_text": "读取设备标识",

		"ad_slot_splash":    "slot_splash",
		"ad_splash_image":   "https://cdn.example.com/splash.png",
		"ad_splash_title":   "开屏",
		"ad_splash_url":     "https://example.com/splash",
		"ad_splash_seconds": "3",
		"ad_slot_feed":      "slot_feed",
		"ad_feed_image":     "https://cdn.example.com/feed.png",
		"ad_feed_title":     "赞助",
		"ad_feed_subtitle":  "广告",
		"ad_feed_url":       "https://example.com/feed",
		"ad_feed_seconds":   "2",
		"ad_feed_interval":  "6",
		"ad_slot_pause":     "slot_pause",
		"ad_pause_title":    "暂停",
		"ad_pause_url":      "https://example.com/pause",
		"ad_pause_seconds":  "5",
		"ad_slot_banner":    "slot_banner",
		"ad_banner_title":   "横幅",
		"ad_banner_url":     "https://example.com/banner",
		"ad_slot_reward":    "slot_reward",
		"ad_reward_title":   "奖励",
		"ad_reward_url":     "https://example.com/reward",
		"ad_reward_seconds": "15",
		"tradplus_app_id":   "tp-9f3c",
		"tradplus_splash":   "tp_splash",
		"tradplus_reward":   "tp_reward",
		"tradplus_feed":     "tp_feed",
		"tradplus_pause":    "tp_pause",
		"tradplus_banner":   "tp_banner",
	})

	ads := startupAds(get, num)

	splash := slotOf(ads, "sdk_startup")
	if splash == nil || splash["description"] != "slot_splash" ||
		splash["image"] != "https://cdn.example.com/splash.png" ||
		splash["url"] != "https://example.com/splash" || splash["seconds"] != 3 {
		t.Fatalf("开屏位字段不完整: %+v", splash)
	}
	feed := slotOf(ads, "sdk_informationflow")
	if feed == nil || feed["subtitle"] != "广告" || feed["interval"] != 6 ||
		feed["url"] != "https://example.com/feed" {
		t.Fatalf("信息流位字段不完整: %+v", feed)
	}
	pause := slotOf(ads, "player_pause")
	if pause == nil || pause["url"] != "https://example.com/pause" || pause["seconds"] != 5 {
		t.Fatalf("暂停位字段不完整: %+v", pause)
	}
	banner := slotOf(ads, "sdk_banner")
	if banner == nil || banner["url"] != "https://example.com/banner" {
		t.Fatalf("横幅位字段不完整: %+v", banner)
	}
	reward := slotOf(ads, "sdk_excitation")
	if reward == nil || reward["url"] != "https://example.com/reward" || reward["seconds"] != 15 {
		t.Fatalf("激励位字段不完整: %+v", reward)
	}
	if ads["ad_consent_text"] != "读取设备标识" {
		t.Fatalf("隐私文案丢失: %v", ads["ad_consent_text"])
	}
	tp := slotOf(ads, "tradplus")
	if tp == nil || tp["app_id"] != "tp-9f3c" || tp["reward"] != "tp_reward" {
		t.Fatalf("TradPlus 凭证不完整: %+v", tp)
	}
}

// TestStartupAdsMasterSwitchClosesEverySlot 总开关关闭时所有位 status=0，
// 客户端据此一律不渲染；素材仍下发，方便运营排查看"是关了还是没配"。
func TestStartupAdsMasterSwitchClosesEverySlot(t *testing.T) {
	get, num := settingsGetter(map[string]string{
		"ad_enabled":      "0",
		"ad_splash_image": "https://cdn.example.com/splash.png",
	})

	ads := startupAds(get, num)
	for _, key := range []string{"sdk_startup", "sdk_informationflow", "player_pause", "sdk_banner", "sdk_excitation"} {
		slot := slotOf(ads, key)
		if slot == nil || slot["status"] != 0 {
			t.Fatalf("%s 在总开关关闭时 status 应为 0: %+v", key, slot)
		}
	}
}
