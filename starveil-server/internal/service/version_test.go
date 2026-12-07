package service

import (
	"context"
	"strings"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type fakeVersionOpsRepo struct {
	AdminOpsRepo
	saved mysql.VersionRow
}

func (f *fakeVersionOpsRepo) SaveVersion(_ context.Context, v mysql.VersionRow) (int, error) {
	f.saved = v
	return 42, nil
}

func TestSaveVersionMultiPlatformValidation(t *testing.T) {
	ctx := context.Background()
	validSHA := strings.Repeat("a", 64)

	t.Run("android requires sha256 and https", func(t *testing.T) {
		repo := &fakeVersionOpsRepo{}
		svc := NewAdminOpsService(repo)
		if _, err := svc.SaveVersion(ctx, mysql.VersionRow{
			Platform: "android", Code: 2, Name: "1.1.0", URL: "https://cdn.example.com/a.apk",
		}); err == nil {
			t.Fatal("expected sha256 required for android")
		}
		if _, err := svc.SaveVersion(ctx, mysql.VersionRow{
			Platform: "android", Code: 2, Name: "1.1.0", URL: "https://cdn.example.com/a.apk", SHA256: validSHA,
		}); err != nil {
			t.Fatalf("android valid version failed: %v", err)
		}
		if repo.saved.Platform != "android" || repo.saved.InstallMode != "" {
			t.Fatalf("unexpected saved android row: %+v", repo.saved)
		}
	})

	t.Run("ios ipa_source and cert_site allow empty sha256", func(t *testing.T) {
		repo := &fakeVersionOpsRepo{}
		svc := NewAdminOpsService(repo)
		if _, err := svc.SaveVersion(ctx, mysql.VersionRow{
			Platform: "ios", InstallMode: "cert_site", Code: 3, Name: "1.2.0", URL: "https://cer.iosk.cn/app/1",
		}); err != nil {
			t.Fatalf("ios cert_site failed: %v", err)
		}
		if repo.saved.Platform != "ios" || repo.saved.InstallMode != "cert_site" {
			t.Fatalf("unexpected saved ios row: %+v", repo.saved)
		}
	})

	t.Run("ios ota accepts itms-services and https signed ipa", func(t *testing.T) {
		repo := &fakeVersionOpsRepo{}
		svc := NewAdminOpsService(repo)
		itms := "itms-services://?action=download-manifest&url=https://cdn.example.com/manifest.plist"
		if _, err := svc.SaveVersion(ctx, mysql.VersionRow{
			Platform: "ios", InstallMode: "ota", Code: 4, Name: "1.3.0", URL: itms,
		}); err != nil {
			t.Fatalf("ios ota itms-services failed: %v", err)
		}
		if _, err := svc.SaveVersion(ctx, mysql.VersionRow{
			Platform: "ios", InstallMode: "ota", Code: 5, Name: "1.4.0", URL: "itms-services://?action=bad&url=http://x",
		}); err == nil {
			t.Fatal("expected invalid itms-services to be rejected")
		}
	})
}
