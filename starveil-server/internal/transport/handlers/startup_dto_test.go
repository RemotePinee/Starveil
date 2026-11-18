package handlers

import "testing"

// TestStartupKeepsConfiguredBottomTabs 钉住"后台配的底部 dock 必须真的下发"。
//
// 这一行曾经被固定成空数组（注释写"service 只解析出逗号串"），于是后台
// 「首页装修 → 底部菜单」怎么改，客户端都退回内置底栏——服务端不报错、日志里也没有痕迹。
// 断言落在映射结果上：条目数、文案、顺序、隐藏位都要跟配置一致。
func TestStartupKeepsConfiguredBottomTabs(t *testing.T) {
	configured := []map[string]any{
		{"id": "home", "label": "首页", "icon": "home", "mode": "home", "visible": true, "order": 0},
		{"id": "member", "label": "会员", "icon": "vip", "mode": "vip", "visible": false, "order": 3},
	}

	out := toStartupDTO(map[string]any{
		"bottom_tabs":  configured,
		"home_modules": []string{"banner", "hot"},
	})

	if len(out.BottomTabs) != 2 {
		t.Fatalf("bottom_tabs 条数 = %d，期望 2（后台配了两个）", len(out.BottomTabs))
	}
	first := out.BottomTabs[0]
	if first.ID != "home" || first.Label != "首页" || first.Icon != "home" || first.Mode != "home" {
		t.Fatalf("第一条底栏被改写: %+v", first)
	}
	if !first.Visible || first.Order != 0 {
		t.Fatalf("第一条底栏的可见位/顺序不对: %+v", first)
	}
	// 隐藏位必须透传：客户端据此不渲染这一栏，吞掉它就等于后台关不掉
	if out.BottomTabs[1].Visible {
		t.Fatalf("visible=false 的底栏被当成可见: %+v", out.BottomTabs[1])
	}
	if out.BottomTabs[1].Order != 3 {
		t.Fatalf("顺序被改写: %+v", out.BottomTabs[1])
	}
	// 首页模块顺序走另一条路（[]string），一起确认没被这次改动带坏
	if len(out.HomeModules) != 2 || out.HomeModules[1] != "hot" {
		t.Fatalf("home_modules = %v，期望 [banner hot]", out.HomeModules)
	}
}

// TestStartupWithoutBottomTabsStaysEmpty 没配底栏时下发空数组而不是 null：
// null 会让客户端走"字段缺失"分支，与"没配"是两种语义。
func TestStartupWithoutBottomTabsStaysEmpty(t *testing.T) {
	out := toStartupDTO(map[string]any{})
	if out.BottomTabs == nil {
		t.Fatal("bottom_tabs 应为空数组而不是 null")
	}
	if len(out.BottomTabs) != 0 {
		t.Fatalf("没配底栏时不该有内容: %+v", out.BottomTabs)
	}
}
