package service

import (
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// TestRedactSettings 锁住“密钥类配置不回显”：后台页面只能看到空值，
// 保存时前端已有的 secretTouched 逻辑会跳过未编辑项，不会把空串写回库。
func TestRedactSettings(t *testing.T) {
	rows := redactSettings([]mysql.SettingPair{
		{Key: "session_secret", Value: "must-not-leak"},
		{Key: "cdn_sign_key", Value: "must-not-leak"},
		{Key: "device_recovery_salt", Value: "must-not-leak"},
		{Key: "ad_ssv_secret", Value: "must-not-leak"},
		{Key: "future_provider_secret", Value: "must-not-leak"},
		{Key: "site_name", Value: "Starveil"},
		{Key: "ad_sdk_appid", Value: "public-id"},
	})

	for _, row := range rows {
		if isSecretSetting(row.Key) && row.Value != "" {
			t.Fatalf("%s 不应回显密钥", row.Key)
		}
	}
	if got := rows[len(rows)-2].Value; got != "Starveil" {
		t.Fatalf("普通配置被误清空: %q", got)
	}
	if got := rows[len(rows)-1].Value; got != "public-id" {
		t.Fatalf("公开 app id 不该被当成密钥: %q", got)
	}
}
