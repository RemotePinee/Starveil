package app

import (
	"strings"
	"testing"
)

// iOS 与 Android 同为原生端：短剧可播、卡片带播放入口。
// 归一化把 iOS 并进 web，会让 iOS 用户拿到「仅限 App 观看」的短剧卡（has_play=false），
// 或在打开 assistant.web_shortplay_filter 时被整条丢掉。
func TestNormalizePlatformKeepsIOSNative(t *testing.T) {
	cases := map[string]string{
		"web":     "web",
		"":        "web",
		"android": "android",
		"app":     "android",
		"ios":     "ios",
		" iOS ":   "ios",
		"iPhone":  "ios",
		"ipad":    "ios",
		"unknown": "web",
	}
	for raw, want := range cases {
		if got := normalizePlatform(raw); got != want {
			t.Errorf("normalizePlatform(%q) = %q, 期望 %q", raw, got, want)
		}
	}
}

// 同一批卡片在不同端的可用性：web 端短剧受限，iOS 端与 Android 一致可播。
func TestNormalizeCardsForPlatformIOSKeepsShortPlay(t *testing.T) {
	newCards := func() []Card {
		return []Card{
			{VodID: 1, VodName: "长视频", Availability: AvailabilityPlayable, HasPlay: true},
			{VodID: 2, VodName: "短剧", IsShortPlay: true, Availability: AvailabilityPlayable, HasPlay: true},
		}
	}

	ios := normalizeCardsForPlatform(newCards(), "ios", true, 10)
	if len(ios) != 2 {
		t.Fatalf("iOS 端短剧不应被过滤，实际 %d 张", len(ios))
	}
	if ios[1].Availability != AvailabilityPlayable || !ios[1].HasPlay {
		t.Fatalf("iOS 端短剧应保留播放入口，实际 %+v", ios[1])
	}

	web := normalizeCardsForPlatform(newCards(), "web", false, 10)
	if len(web) != 2 || web[1].Availability != AvailabilityAppOnly || web[1].HasPlay {
		t.Fatalf("web 端短剧应标为 app_only 且不可播，实际 %+v", web)
	}

	if filtered := normalizeCardsForPlatform(newCards(), "web", true, 10); len(filtered) != 1 {
		t.Fatalf("web 端开启短剧过滤后应只剩长视频，实际 %d 张", len(filtered))
	}
}

// 交给模型的端名必须区分 iOS 与 web，否则模型会把 iOS 用户当成网页端劝退。
func TestBuildCAgentInstructionsLabelsIOS(t *testing.T) {
	ios := buildCAgentInstructions("ios", false, false, 6)
	if !strings.Contains(ios, "当前客户端：iOS App") {
		t.Fatalf("iOS 指令缺少端名: %s", ios)
	}
	if strings.Contains(ios, "web 端无法播放短剧") {
		t.Fatalf("iOS 指令不应带 web 端限制: %s", ios)
	}

	web := buildCAgentInstructions("web", false, false, 6)
	if !strings.Contains(web, "当前客户端：web") || !strings.Contains(web, "web 端无法播放短剧") {
		t.Fatalf("web 指令应保留短剧限制: %s", web)
	}
}
