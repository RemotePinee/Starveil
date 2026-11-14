package account

import (
	"testing"
	"time"
)

func TestHashPasswordRoundTrip(t *testing.T) {
	hash, err := HashPassword("p@ssw0rd")
	if err != nil {
		t.Fatalf("生成哈希失败: %v", err)
	}
	if len(hash) == 0 || hash[:13] != "pbkdf2_sha256" {
		t.Fatalf("哈希缺少算法前缀: %q", hash)
	}
	ok, upgrade, err := VerifyPassword("p@ssw0rd", hash)
	if err != nil || !ok || upgrade {
		t.Fatalf("正确口令应通过且无需升级: ok=%v upgrade=%v err=%v", ok, upgrade, err)
	}
	ok, _, err = VerifyPassword("wrong", hash)
	if err != nil || ok {
		t.Fatalf("错误口令必须拒绝: ok=%v err=%v", ok, err)
	}
}

func TestHashPasswordUsesRandomSalt(t *testing.T) {
	a, _ := HashPassword("same")
	b, _ := HashPassword("same")
	if a == b {
		t.Fatal("相同口令必须产生不同哈希（盐随机）")
	}
}

func TestVerifyLegacyMD5NeedsUpgrade(t *testing.T) {
	stored := MD5Password("oldpass")
	ok, upgrade, err := VerifyPassword("oldpass", stored)
	if err != nil || !ok {
		t.Fatalf("旧 md5 口令应能登录: ok=%v err=%v", ok, err)
	}
	if !upgrade {
		t.Fatal("旧 md5 校验通过后必须标记为需要升级")
	}
}

func TestVerifyBareMD5FromMacCMS(t *testing.T) {
	// macCMS 原样导入时可能只有裸 md5（无前缀）
	bare := "5f4dcc3b5aa765d61d8327deb882cf99" // md5("password")
	ok, upgrade, err := VerifyPassword("password", bare)
	if err != nil || !ok || !upgrade {
		t.Fatalf("裸 md5 应可登录并升级: ok=%v upgrade=%v err=%v", ok, upgrade, err)
	}
}

func TestVerifyPasswordRejectsGarbage(t *testing.T) {
	for _, bad := range []string{"", "plain-text", "pbkdf2_sha256$abc$x$y"} {
		if _, _, err := VerifyPassword("x", bad); err == nil {
			t.Fatalf("非法哈希 %q 应报错", bad)
		}
	}
}

func TestUserCheckMatchesLegacyFormula(t *testing.T) {
	// 与旧插件公式一致：md5(salt-username-id-)
	got := UserCheck("abc123", "alice", 42)
	if len(got) != 32 {
		t.Fatalf("user_check 应为 32 位十六进制: %q", got)
	}
	if !VerifyUserCheck(got, "abc123", "alice", 42) {
		t.Fatal("自算的 user_check 应通过校验")
	}
	if VerifyUserCheck(got, "abc123", "alice", 43) {
		t.Fatal("用户 id 变化后必须校验失败")
	}
	if VerifyUserCheck(got, "abc123", "bob", 42) {
		t.Fatal("用户名变化后必须校验失败")
	}
}

func TestSessionSaltShape(t *testing.T) {
	salt, err := SessionSalt()
	if err != nil {
		t.Fatalf("生成盐失败: %v", err)
	}
	if len(salt) != 32 {
		t.Fatalf("盐应为 32 位十六进制: %q", salt)
	}
}

func TestIsVIP(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	if IsVIP(0, now.AddDate(1, 0, 0), now) {
		t.Fatal("无会员组不应判为 VIP")
	}
	if !IsVIP(3, now.AddDate(0, 0, 1), now) {
		t.Fatal("未过期的会员应为 VIP")
	}
	if IsVIP(3, now.Add(-time.Hour), now) {
		t.Fatal("已过期不应判为 VIP")
	}
}
