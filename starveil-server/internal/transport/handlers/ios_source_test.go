package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/service"
	"github.com/RemotePinee/starveil-server/internal/transport"
)

type fakeVersionContentRepo struct {
	service.ClientContentRepo
	latest    map[string]any
	published []mysql.VersionRow
}

func (f *fakeVersionContentRepo) LatestVersion(_ context.Context, _ string) (map[string]any, error) {
	return f.latest, nil
}

func (f *fakeVersionContentRepo) PublishedVersions(_ context.Context, _ string, _ int) ([]mysql.VersionRow, error) {
	return f.published, nil
}

func TestIOSVersionOTARewriteAndSourceEndpoints(t *testing.T) {
	repo := &fakeVersionContentRepo{
		latest: map[string]any{
			"id":           7,
			"install_mode": "ota",
			"code":         12,
			"name":         "1.2.0",
			"url":          "https://cdn.example.com/starveil-signed.ipa",
			"sha256":       "",
			"force":        true,
			"changelog":    "新增在线更新",
		},
		published: []mysql.VersionRow{
			{
				ID: 8, Platform: "ios", InstallMode: "ipa_source", Code: 13, Name: "1.3.0",
				URL: "https://cdn.example.com/starveil-unsigned.ipa", Changelog: "开源直链", CreatedAt: "2026-12-08",
			},
			{
				ID: 7, Platform: "ios", InstallMode: "ota", Code: 12, Name: "1.2.0",
				URL: "https://cdn.example.com/starveil-signed.ipa?a=1&b=2", Changelog: "OTA 签名包", CreatedAt: "2026-12-07",
			},
			{
				ID: 6, Platform: "ios", InstallMode: "cert_site", Code: 11, Name: "1.1.0",
				URL: "https://cer.iosk.cn/app/starveil", Changelog: "证书站", CreatedAt: "2026-12-06",
			},
		},
	}

	d := transport.NewDispatcher()
	h := NewClientContent(nil, service.NewClientContentService(repo, nil))
	h.Register(d)

	// 1. v1.main/version?platform=ios auto-wraps OTA https IPA into itms-services://
	req := httptest.NewRequest(http.MethodGet, "/api/v1.main/version?platform=ios", nil)
	req.Host = "apii.webui.asia"
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("version status = %d", rec.Code)
	}
	var env struct {
		Code int `json:"code"`
		Data struct {
			URL         string `json:"url"`
			InstallMode string `json:"install_mode"`
			Force       bool   `json:"force"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode version: %v", err)
	}
	if env.Data.InstallMode != "ota" || !strings.HasPrefix(env.Data.URL, "itms-services://?action=download-manifest&url=") {
		t.Fatalf("unexpected ota url: %+v", env.Data)
	}

	// 2. iosSource.json returns raw AltStore/SideStore JSON containing only ipa_source rows
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1.main/iosSource.json", nil)
	rec2 := httptest.NewRecorder()
	d.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("iosSource status = %d", rec2.Code)
	}
	var source altSourceDoc
	if err := json.Unmarshal(rec2.Body.Bytes(), &source); err != nil {
		t.Fatalf("decode iosSource: %v", err)
	}
	if len(source.Apps) != 1 || len(source.Apps[0].Versions) != 1 || source.Apps[0].Versions[0].BuildVersion != "13" {
		t.Fatalf("unexpected iosSource doc: %+v", source)
	}

	// 3. iosManifest.plist returns valid XML with escaped &
	req3 := httptest.NewRequest(http.MethodGet, "/api/v1.main/iosManifest.plist?id=7", nil)
	rec3 := httptest.NewRecorder()
	d.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusOK {
		t.Fatalf("iosManifest status = %d", rec3.Code)
	}
	body := rec3.Body.String()
	if !strings.Contains(body, "com.starveil.ios") || !strings.Contains(body, "starveil-signed.ipa?a=1&amp;b=2") {
		t.Fatalf("unexpected manifest plist: %s", body)
	}
}
