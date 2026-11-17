// Package dto 是客户端 API 响应体的契约层：一个接口一个具名 struct，
// 字段名与类型逐字对齐客户端 `core/network/.../dto/*.kt` 的 `@SerialName` 与声明类型。
//
// 三条不能动的规则（违反不会报错，只会让页面静默显示默认值）：
//  1. 字段名一律 snake_case 原文，不美化、不加前缀；
//  2. 客户端声明为 Int 的布尔语义字段（signed / claimed / done / ok / unlocked）
//     出 1/0，不是 true/false——客户端按 `!= 0` 判断，布尔会让整包解析失败；
//  3. 客户端声明为 Long 的时间字段出 int64 秒级时间戳，不是
//     "2006-01-02 15:04:05" 字符串。
//
// `data` 是裸字符串的接口（v1.gbook、v1.user/ulog、
// v1.vod/videoProgress 写、v1.auth/findpass、registerSms、findpasssms）
// 不建 struct：客户端声明的是 `ApiEnvelopeDto<String>`，下发对象会解析失败，
// handler 直接把 string 交给 transport.OK。
//
// v1.user/buypopedom 曾在这个名单里，已随「积分兑换统一到 member_plan」下线
// （积分兑换只保留 v1.user/group，参数 plan_id，data 是 GroupUpgradeDto 对象）。
package dto

import (
	"strings"
	"time"
)

// timeLayouts 列出仓库真实产出的时间字符串格式：日志/消息用分钟精度，其余用秒精度。
//
// 用函数返回而不是包级变量：这张表只服务"解析失败就出 0"的兜底路径，
// 每次重建的成本可忽略；做成变量则任何包都能悄悄改写解析格式。
func timeLayouts() []string {
	return []string{
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	}
}

// PageResp 对应客户端 `PageDto<T>`：字段名与客户端完全一致。
type PageResp[T any] struct {
	Total int `json:"total"`
	Page  int `json:"page"`
	Limit int `json:"limit"`
	List  []T `json:"list"`
}

// NewPage 构造分页壳；list 为 nil 时出空数组。
// 客户端把缺字段/ null 都当默认值，但空数组能让 UI 直接判定"这页没内容"。
func NewPage[T any](total, page, limit int, list []T) PageResp[T] {
	if list == nil {
		list = []T{}
	}
	return PageResp[T]{Total: total, Page: page, Limit: limit, List: list}
}

// UnixSeconds 把时间转成客户端要的秒级时间戳；零值出 0（客户端把 0 当"没有"）。
func UnixSeconds(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}

// UnixSecondsOf 把库里以字符串存的时间转成秒级时间戳。
//
// 为什么必须换：客户端这几个字段声明成 Long，原样下发 "2026-11-16 10:00" 会让
// 整个响应解析失败（不是单字段变 0）。解析不了出 0，坏数据不连带整个列表页挂掉。
func UnixSecondsOf(raw string) int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	for _, layout := range timeLayouts() {
		if t, err := time.ParseInLocation(layout, raw, time.Local); err == nil {
			return t.Unix()
		}
	}
	return 0
}
