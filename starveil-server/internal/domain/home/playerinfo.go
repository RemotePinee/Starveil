package home

import (
	"encoding/json"
	"fmt"
	"strings"
)

// PlayerInfo 是播放器全局配置，字段与老苹果CMS 插件的 `player_info` 一一对应。
//
// 老后端把它存在 setting 表的一个键里（JSON 或"只填解析接口"的裸字符串），
// 客户端（Android/iOS）按这几个字段决定：解析接口、直链正则、请求头、红果解密开关。
// Go 后端此前只下发空的 PlayerInfo，导致红果开关与规则永远到不了客户端。
type PlayerInfo struct {
	Parse2       string
	Features     string
	IsSetHead    string
	Headers      string
	Hongguo      string
	HongguoMatch string
}

// ParsePlayerInfo 解析 setting.player_info。
//
// 兼容老插件的两种写法：
//  1. 完整 JSON：{"parse2":..,"features":..,"issethead":..,"headers":..,"hongguo":..,"hongguo_match":..}
//  2. 只填一个解析接口地址：整串当 parse2，其余为空（老后台最常见的配置）。
//
// 红果开关只认 1/true/on/yes，其余一律当关闭：写错值不能让全站片源都进解密分支。
func ParsePlayerInfo(raw string) PlayerInfo {
	out := PlayerInfo{Hongguo: "0"}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	if !strings.HasPrefix(raw, "{") {
		out.Parse2 = raw
		return out
	}

	var decoded map[string]any
	if err := json.Unmarshal([]byte(raw), &decoded); err != nil {
		// JSON 写坏了不能让详情页 500：按"没配置"处理，播放在客户端会回落到默认解析。
		return out
	}
	out.Parse2 = textValue(decoded["parse2"])
	out.Features = textValue(decoded["features"])
	out.IsSetHead = textValue(decoded["issethead"])
	out.Headers = textValue(decoded["headers"])
	out.Hongguo = switchValue(decoded["hongguo"])
	out.HongguoMatch = textValue(decoded["hongguo_match"])
	return out
}

// textValue 把 JSON 里的任意标量转成字符串。
//
// 老后台的键值编辑器可能把 "1" 存成数字 1，直接断言 string 会 panic 或丢字段；
// 这里统一收口，布尔按 PHP 的 (string) 语义输出 "1"/""。
func textValue(v any) string {
	switch value := v.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(value)
	case bool:
		if value {
			return "1"
		}
		return ""
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}

// switchValue 归一化 0/1 开关：只有明确开启才出 "1"。
func switchValue(v any) string {
	switch strings.ToLower(textValue(v)) {
	case "1", "true", "on", "yes":
		return "1"
	default:
		return "0"
	}
}

// MatchesHongguo 判断一个播放地址是否要走红果解密。
//
// 规则与 Android 的 HongguoConfig.matches 完全一致：开关打开 + 地址命中任意一条
// 逗号分隔的子串。Web 侧只拿它做"仅 App 可播"的判断，不做解密。
func (p PlayerInfo) MatchesHongguo(url string) bool {
	if p.Hongguo != "1" || strings.TrimSpace(url) == "" {
		return false
	}
	for _, pattern := range strings.Split(p.HongguoMatch, ",") {
		if pattern = strings.TrimSpace(pattern); pattern != "" && strings.Contains(url, pattern) {
			return true
		}
	}
	return false
}
