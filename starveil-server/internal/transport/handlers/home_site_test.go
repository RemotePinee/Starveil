package handlers

import "testing"

// TestToSiteDTO 钉住站点信息六个字段一一对应。
// 后台的键名是站点域自己的命名，漏一个就有一块 Web 页头/页脚永远空着。
func TestToSiteDTO(t *testing.T) {
	out := toSiteDTO(map[string]string{
		"site_name":        "星幕",
		"site_url":         "https://example.com",
		"site_logo":        "/uploads/logo.png",
		"site_icp":         "京ICP备00000000号",
		"site_keywords":    "短剧,影视",
		"site_description": "免费短剧",
	})

	if out.Name != "星幕" || out.URL != "https://example.com" ||
		out.Logo != "/uploads/logo.png" || out.ICP != "京ICP备00000000号" ||
		out.Keywords != "短剧,影视" || out.Description != "免费短剧" {
		t.Fatalf("站点字段映射不完整: %+v", out)
	}
}

// TestToSiteDTOMissingKeysStayEmpty 没配的键出空串，Web 端据此显示"未配置"，
// 不需要再区分字段缺失与空值。
func TestToSiteDTOMissingKeysStayEmpty(t *testing.T) {
	out := toSiteDTO(nil)
	if out.Name != "" || out.URL != "" || out.Logo != "" ||
		out.ICP != "" || out.Keywords != "" || out.Description != "" {
		t.Fatalf("缺配置时应为全空串: %+v", out)
	}
}
