package account

import (
	"crypto/hmac"
	//nolint:gosec // 只为校验/生成旧 md5 口令，验证通过后立刻升级为 PBKDF2
	"crypto/md5"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

// 口令哈希采用 PBKDF2-HMAC-SHA256（标准库实现，无需第三方依赖）。
//
// 参数选择：10 万次迭代在 aarch64 路由器上约 80ms，登录频率低、代价可接受；
// 盐长 16 字节、输出 32 字节。
const (
	pbkdf2Iterations = 100_000
	pbkdf2SaltBytes  = 16
	pbkdf2KeyBytes   = 32
	hashPrefix       = "pbkdf2_sha256"
	legacyPrefix     = "md5"
)

// HashPassword 生成带算法前缀的哈希串：pbkdf2_sha256$<iter>$<salt>$<key>。
//
// 前缀是必须的：迁移期同时存在旧 md5 与新哈希，验证时靠它分流。
func HashPassword(password string) (string, error) {
	salt := make([]byte, pbkdf2SaltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("account: 生成盐失败: %w", err)
	}
	key := pbkdf2Key([]byte(password), salt, pbkdf2Iterations, pbkdf2KeyBytes)
	return fmt.Sprintf("%s$%d$%s$%s",
		hashPrefix, pbkdf2Iterations,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key)), nil
}

// VerifyPassword 校验口令，返回 (是否匹配, 是否需要升级哈希)。
//
// 需要升级的情况：老库里存的是 md5，验证通过后调用方应立刻用 HashPassword
// 覆盖，下次登录就走新算法。这样迁移是无感的、可渐进完成的。
func VerifyPassword(password, stored string) (ok bool, needUpgrade bool, err error) {
	switch {
	case strings.HasPrefix(stored, hashPrefix+"$"):
		return verifyPBKDF2(password, stored)
	case strings.HasPrefix(stored, legacyPrefix+"$"):
		return verifyLegacyMD5(password, strings.TrimPrefix(stored, legacyPrefix+"$"))
	case len(stored) == 32 && isHex(stored):
		// 迁移前直接存的裸 md5（macCMS 原样导入时会遇到）
		return verifyLegacyMD5(password, stored)
	default:
		return false, false, fmt.Errorf("account: 未知的口令格式")
	}
}

// MD5Password 生成旧格式哈希，仅用于兼容导入与测试。
func MD5Password(password string) string {
	//nolint:gosec // 只用于构造迁移期样本，不参与新口令存储
	sum := md5.Sum([]byte(password))
	return legacyPrefix + "$" + hex.EncodeToString(sum[:])
}

func verifyPBKDF2(password, stored string) (bool, bool, error) {
	parts := strings.Split(stored, "$")
	if len(parts) != 4 {
		return false, false, fmt.Errorf("account: 哈希格式非法")
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter <= 0 {
		return false, false, fmt.Errorf("account: 迭代次数非法")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return false, false, fmt.Errorf("account: 盐解码失败")
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[3])
	if err != nil {
		return false, false, fmt.Errorf("account: 摘要解码失败")
	}
	got := pbkdf2Key([]byte(password), salt, iter, len(want))
	// 恒定时间比较：避免按字节提前返回带来的计时侧信道
	equal := subtle.ConstantTimeCompare(got, want) == 1
	return equal, false, nil
}

func verifyLegacyMD5(password, storedHex string) (bool, bool, error) {
	//nolint:gosec // 校验旧库里的 md5；通过后调用方会升级为 PBKDF2
	sum := md5.Sum([]byte(password))
	got := hex.EncodeToString(sum[:])
	equal := subtle.ConstantTimeCompare([]byte(got), []byte(strings.ToLower(storedHex))) == 1
	// md5 通过校验说明需要升级到 pbkdf2
	return equal, equal, nil
}

// pbkdf2Key 是 RFC 8018 的 PBKDF2-HMAC-SHA256 实现。
func pbkdf2Key(password, salt []byte, iter, keyLen int) []byte {
	prf := hmac.New(sha256.New, password)
	hashLen := prf.Size()
	blocks := (keyLen + hashLen - 1) / hashLen

	out := make([]byte, 0, blocks*hashLen)
	buf := make([]byte, 4)
	for block := 1; block <= blocks; block++ {
		prf.Reset()
		prf.Write(salt)
		buf[0] = byte(block >> 24)
		buf[1] = byte(block >> 16)
		buf[2] = byte(block >> 8)
		buf[3] = byte(block)
		prf.Write(buf)
		u := prf.Sum(nil)
		t := make([]byte, len(u))
		copy(t, u)
		for i := 1; i < iter; i++ {
			prf.Reset()
			prf.Write(u)
			u = prf.Sum(u[:0])
			for j := range t {
				t[j] ^= u[j]
			}
		}
		out = append(out, t...)
	}
	return out[:keyLen]
}

func isHex(s string) bool {
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}
