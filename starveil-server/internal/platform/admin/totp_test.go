package admin

import (
	"testing"
	"time"
)

// RFC 6238 的 SHA-1 测试向量（截取 6 位）。
func TestTOTPCodeRFC6238(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" // base32("12345678901234567890")
	cases := []struct {
		unix int64
		want string
	}{
		{59, "287082"},
		{1111111109, "081804"},
		{1111111111, "050471"},
		{1234567890, "005924"},
		{2000000000, "279037"},
	}
	for _, c := range cases {
		got, err := TOTPCode(secret, time.Unix(c.unix, 0))
		if err != nil {
			t.Fatalf("TOTPCode(%d): %v", c.unix, err)
		}
		if got != c.want {
			t.Fatalf("TOTPCode(%d) = %s, want %s", c.unix, got, c.want)
		}
	}
}

func TestVerifyTOTPAllowsOneStepSkew(t *testing.T) {
	secret := "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	now := time.Unix(1_700_000_000, 0)
	code, err := TOTPCode(secret, now)
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyTOTP(secret, code, now.Add(20*time.Second)) {
		t.Fatal("下一步窗口内应通过")
	}
	if VerifyTOTP(secret, code, now.Add(2*time.Minute)) {
		t.Fatal("超出窗口不应通过")
	}
	if VerifyTOTP(secret, "abcdef", now) {
		t.Fatal("非数字码不应通过")
	}
}

func TestGenerateTOTPSecretShape(t *testing.T) {
	secret, err := GenerateTOTPSecret()
	if err != nil {
		t.Fatal(err)
	}
	if len(secret) != 32 {
		t.Fatalf("secret 长度 = %d, want 32", len(secret))
	}
	if _, err := decodeTOTPSecret(secret); err != nil {
		t.Fatalf("生成的 secret 无法解码: %v", err)
	}
}
