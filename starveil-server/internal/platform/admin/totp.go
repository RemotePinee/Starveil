package admin

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // TOTP(RFC 6238) 规定 HMAC-SHA1，不是自选弱算法
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// TOTP 参数：30 秒一步、6 位、SHA-1。与 Google Authenticator / 1Password 默认一致。
const (
	totpPeriod = 30
	totpDigits = 6
	totpSkew   = 1 // 允许前后各一步，容忍客户端时钟偏差
)

// GenerateTOTPSecret 生成 160 位随机 Base32 secret（无 padding）。
func GenerateTOTPSecret() (string, error) {
	buf := make([]byte, 20)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("admin: 生成 TOTP secret 失败: %w", err)
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(buf), nil
}

// OTPAuthURL 生成 authenticator 可导入的 otpauth URL。
func OTPAuthURL(secret, account, issuer string) string {
	label := url.PathEscape(issuer + ":" + account)
	q := url.Values{}
	q.Set("secret", secret)
	q.Set("issuer", issuer)
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// TOTPCode 计算某一时刻的 6 位动态码。
func TOTPCode(secret string, at time.Time) (string, error) {
	key, err := decodeTOTPSecret(secret)
	if err != nil {
		return "", err
	}
	counter := uint64(at.Unix() / totpPeriod)
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)

	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(msg[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[offset]&0x7f) << 24) |
		(uint32(sum[offset+1]) << 16) |
		(uint32(sum[offset+2]) << 8) |
		uint32(sum[offset+3])
	return fmt.Sprintf("%06d", code%1_000_000), nil
}

// VerifyTOTP 校验动态码，允许前后各一步时钟偏差。
func VerifyTOTP(secret, code string, at time.Time) bool {
	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return false
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return false
		}
	}
	for skew := -totpSkew; skew <= totpSkew; skew++ {
		want, err := TOTPCode(secret, at.Add(time.Duration(skew*totpPeriod)*time.Second))
		if err != nil {
			return false
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) == 1 {
			return true
		}
	}
	return false
}

func decodeTOTPSecret(secret string) ([]byte, error) {
	normalized := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(secret), " ", ""))
	if normalized == "" {
		return nil, fmt.Errorf("admin: TOTP secret 为空")
	}
	// 补 padding，兼容用户从 authenticator 手动输入的 16/32 位 secret。
	if m := len(normalized) % 8; m != 0 {
		normalized += strings.Repeat("=", 8-m)
	}
	key, err := base32.StdEncoding.DecodeString(normalized)
	if err != nil || len(key) < 10 {
		return nil, fmt.Errorf("admin: TOTP secret 非法")
	}
	return key, nil
}
