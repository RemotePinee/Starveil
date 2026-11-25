package handlers

import (
	"context"
	"net/http"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

type fakeVersionLookup struct {
	lastPlatform string
	url          string
}

func (f *fakeVersionLookup) Version(_ context.Context, platform string) (map[string]any, error) {
	f.lastPlatform = platform
	return map[string]any{"url": f.url}, nil
}

// TestToSiteDTO 钉住站点信息各字段一一对应。
// 后台的键名是站点域自己的命名，漏一个就有一块 Web 页头/页脚/下载弹窗永远空着。
func TestToSiteDTO(t *testing.T) {
	out := toSiteDTO(map[string]string{
		"site_name":                "星幕",
		"site_url":                 "https://example.com",
		"site_logo":                "/uploads/logo.png",
		"site_icp":                 "京ICP备00000000号",
		"site_keywords":            "短剧,影视",
		"site_description":         "免费短剧",
		"app_download_android_url": "  https://dl.example.com/starveil.apk  ",
	})

	if out.Name != "星幕" || out.URL != "https://example.com" ||
		out.Logo != "/uploads/logo.png" || out.ICP != "京ICP备00000000号" ||
		out.Keywords != "短剧,影视" || out.Description != "免费短剧" ||
		out.AppDownloadAndroidURL != "https://dl.example.com/starveil.apk" {
		t.Fatalf("站点字段映射不完整: %+v", out)
	}
}

// TestToSiteDTOMissingKeysStayEmpty 没配的键出空串，Web 端据此显示"未配置"，
// 不需要再区分字段缺失与空值。
func TestToSiteDTOMissingKeysStayEmpty(t *testing.T) {
	out := toSiteDTO(nil)
	if out.Name != "" || out.URL != "" || out.Logo != "" ||
		out.ICP != "" || out.Keywords != "" || out.Description != "" ||
		out.AppDownloadAndroidURL != "" {
		t.Fatalf("缺配置时应为全空串: %+v", out)
	}
}

func TestSiteFallsBackToLatestAndroidVersionURL(t *testing.T) {
	d := transport.NewDispatcher()
	versions := &fakeVersionLookup{url: "  https://cdn.example.com/starveil-0.2.0.apk  "}
	NewHome(service.NewHomeService(&fakeHome{settings: map[string]string{"site_name": "星幕"}})).
		WithVersions(versions).
		Register(d)

	code, data := homeRequest(t, d, "/api/v1.main/site")
	if code != http.StatusOK {
		t.Fatalf("code 应为 200，实际 %d", code)
	}
	if versions.lastPlatform != "android" {
		t.Fatalf("期望查询 android 平台最新版本，实际 %q", versions.lastPlatform)
	}
	if got := data["app_download_android_url"]; got != "https://cdn.example.com/starveil-0.2.0.apk" {
		t.Fatalf("未单独配置时应回落版本下发地址，实际 %#v", got)
	}
}

func TestSitePrefersExplicitDownloadURLOverVersionFallback(t *testing.T) {
	d := transport.NewDispatcher()
	versions := &fakeVersionLookup{url: "https://cdn.example.com/starveil-0.2.0.apk"}
	NewHome(service.NewHomeService(&fakeHome{settings: map[string]string{
		"app_download_android_url": "https://dl.example.com/landing",
	}})).WithVersions(versions).Register(d)

	code, data := homeRequest(t, d, "/api/v1.main/site")
	if code != http.StatusOK {
		t.Fatalf("code 应为 200，实际 %d", code)
	}
	if versions.lastPlatform != "" {
		t.Fatalf("已显式配置时不该再查版本下发，实际查了 %q", versions.lastPlatform)
	}
	if got := data["app_download_android_url"]; got != "https://dl.example.com/landing" {
		t.Fatalf("应优先保留站点设置的显式地址，实际 %#v", got)
	}
}
