package handlers

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
	"github.com/RemotePinee/starveil-server/internal/transport/dto"
)

const (
	iosBundleIdentifier = "com.starveil.ios"
	iosAppDisplayName   = "星幕"
	iosMinOSVersion     = "16.0"
	iosSourcePath       = "/api/v1.main/iosSource.json"
	iosManifestPath     = "/api/v1.main/iosManifest.plist"
)

// enrichIOSVersionResp 补齐 iOS 专属字段：
//   - 当分发模式为 ota 且库里存的是签名 IPA 的 https 链接时，自动组装 itms-services:// 直装地址；
//   - 当存在已发布 ipa_source 版本时，附带标准软件源 JSON 地址（供 SideStore / AltStore / 轻松签一键导入）。
func (h *ClientContent) enrichIOSVersionResp(r *http.Request, raw map[string]any, resp *dto.VersionResp) {
	if resp.Code <= 0 {
		return
	}
	base := requestBaseURL(r)
	mode := strings.TrimSpace(resp.InstallMode)
	if mode == "" {
		if strings.HasPrefix(strings.ToLower(resp.URL), "itms-services://") {
			mode = "ota"
		} else {
			mode = "ipa_source"
		}
		resp.InstallMode = mode
	}
	if mode == "ota" && strings.HasPrefix(strings.ToLower(resp.URL), "https://") && base != "" {
		manifestURL := base + iosManifestPath
		if id := anyInt(raw["id"]); id > 0 {
			manifestURL += "?id=" + strconv.Itoa(id)
		}
		resp.URL = "itms-services://?action=download-manifest&url=" + url.QueryEscape(manifestURL)
	}
	if base != "" && mode == "ipa_source" {
		resp.SourceURL = base + iosSourcePath
	}
}

type altSourceDoc struct {
	Name       string         `json:"name"`
	Identifier string         `json:"identifier"`
	Subtitle   string         `json:"subtitle"`
	Apps       []altSourceApp `json:"apps"`
}

type altSourceApp struct {
	Name                 string             `json:"name"`
	BundleIdentifier     string             `json:"bundleIdentifier"`
	DeveloperName        string             `json:"developerName"`
	Subtitle             string             `json:"subtitle"`
	LocalizedDescription string             `json:"localizedDescription"`
	TintColor            string             `json:"tintColor"`
	Version              string             `json:"version"`
	VersionDate          string             `json:"versionDate"`
	VersionDescription   string             `json:"versionDescription"`
	DownloadURL          string             `json:"downloadURL"`
	Versions             []altSourceVersion `json:"versions"`
}

type altSourceVersion struct {
	Version              string `json:"version"`
	BuildVersion         string `json:"buildVersion"`
	Date                 string `json:"date"`
	LocalizedDescription string `json:"localizedDescription"`
	DownloadURL          string `json:"downloadURL"`
	MinOSVersion         string `json:"minOSVersion"`
}

// iosSource 输出兼容 AltStore / SideStore / Feather / 轻松签 / 证书站软件源的裸 JSON（不包 {code,msg,data}）。
func (h *ClientContent) iosSource(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.PublishedVersions(r.Context(), "ios", 20)
	if err != nil {
		failInternal(w, r, "生成 iOS 软件源失败", err)
		return
	}
	versions := make([]altSourceVersion, 0, len(list))
	for _, row := range list {
		if !isIPASourceRow(row) {
			continue
		}
		versions = append(versions, altSourceVersion{
			Version:              row.Name,
			BuildVersion:         strconv.Itoa(row.Code),
			Date:                 row.CreatedAt,
			LocalizedDescription: row.Changelog,
			DownloadURL:          row.URL,
			MinOSVersion:         iosMinOSVersion,
		})
	}
	doc := altSourceDoc{
		Name:       "星幕 Starveil",
		Identifier: iosBundleIdentifier + ".source",
		Subtitle:   "星幕官方 iOS 更新源",
		Apps:       []altSourceApp{},
	}
	if len(versions) > 0 {
		latest := versions[0]
		doc.Apps = []altSourceApp{{
			Name:                 iosAppDisplayName,
			BundleIdentifier:     iosBundleIdentifier,
			DeveloperName:        "Starveil",
			Subtitle:             "星幕 iOS 影院客户端",
			LocalizedDescription: latest.LocalizedDescription,
			TintColor:            "#1B2436",
			Version:              latest.Version,
			VersionDate:          latest.Date,
			VersionDescription:   latest.LocalizedDescription,
			DownloadURL:          latest.DownloadURL,
			Versions:             versions,
		}}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=120")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(doc)
}

func isIPASourceRow(row mysql.VersionRow) bool {
	if row.Code <= 0 || !strings.HasPrefix(strings.ToLower(strings.TrimSpace(row.URL)), "https://") {
		return false
	}
	mode := strings.ToLower(strings.TrimSpace(row.InstallMode))
	return mode == "" || mode == "ipa_source"
}

// iosManifest 输出苹果标准 OTA 安装 manifest.plist（用于企业签 / 超级签 / Ad-Hoc 签名 IPA 一键覆盖安装）。
func (h *ClientContent) iosManifest(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.PublishedVersions(r.Context(), "ios", 20)
	if err != nil {
		failInternal(w, r, "生成 OTA manifest 失败", err)
		return
	}
	targetID := atoi(r.URL.Query().Get("id"))
	target, ok := selectOTARow(list, targetID)
	if !ok {
		http.NotFound(w, r)
		return
	}
	body := buildOTAManifestPlist(target)
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(body))
}

func selectOTARow(list []mysql.VersionRow, targetID int) (mysql.VersionRow, bool) {
	for _, row := range list {
		if targetID > 0 && row.ID != targetID {
			continue
		}
		if row.InstallMode == "ota" && strings.HasPrefix(strings.ToLower(strings.TrimSpace(row.URL)), "https://") {
			return row, true
		}
	}
	return mysql.VersionRow{}, false
}

func buildOTAManifestPlist(row mysql.VersionRow) string {
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>items</key>
  <array>
    <dict>
      <key>assets</key>
      <array>
        <dict>
          <key>kind</key>
          <string>software-package</string>
          <key>url</key>
          <string>%s</string>
        </dict>
      </array>
      <key>metadata</key>
      <dict>
        <key>bundle-identifier</key>
        <string>%s</string>
        <key>bundle-version</key>
        <string>%s</string>
        <key>kind</key>
        <string>software</string>
        <key>title</key>
        <string>%s</string>
      </dict>
    </dict>
  </array>
</dict>
</plist>
`, xmlEscapeText(row.URL), iosBundleIdentifier, xmlEscapeText(row.Name), iosAppDisplayName)
}

func xmlEscapeText(raw string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(raw))
	return b.String()
}
