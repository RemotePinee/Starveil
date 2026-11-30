// Package llmconfig 解析助手模型配置：后台设置优先、env 整体回退，密钥加密存储。
package llmconfig

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
)

// ErrNoSecretKey 表示未配置或格式非法的 ASSISTANT_SECRET_KEY。
var ErrNoSecretKey = errors.New("assistant: 未配置 ASSISTANT_SECRET_KEY（32 字节 hex/base64）")

// Secret 是 AES-256-GCM 主密钥；只存在内存，不落库、不进日志。
type Secret struct{ aead cipher.AEAD }

// SecretFromEnv 从 ASSISTANT_SECRET_KEY 读主密钥：64 hex 或 44 字符 base64。
func SecretFromEnv() (*Secret, error) {
	return secretFrom(os.Getenv("ASSISTANT_SECRET_KEY"))
}

func secretFrom(raw string) (*Secret, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, ErrNoSecretKey
	}
	key, err := hex.DecodeString(raw)
	if err != nil {
		var derr error
		key, derr = base64.StdEncoding.DecodeString(raw)
		if derr != nil {
			return nil, ErrNoSecretKey
		}
	}
	if len(key) != 32 {
		return nil, ErrNoSecretKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrNoSecretKey
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, ErrNoSecretKey
	}
	return &Secret{aead: aead}, nil
}

// Encrypt 返回 base64(nonce||ciphertext)；空明文返回空串。
func (s *Secret) Encrypt(plain string) (string, error) {
	if s == nil {
		return "", ErrNoSecretKey
	}
	if plain == "" {
		return "", nil
	}
	nonce := make([]byte, s.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("assistant: 加密随机数失败: %w", err)
	}
	out := s.aead.Seal(nonce, nonce, []byte(plain), nil)
	return base64.StdEncoding.EncodeToString(out), nil
}

// Decrypt 解 base64(nonce||ciphertext)；空串返回空串。
func (s *Secret) Decrypt(enc string) (string, error) {
	if s == nil {
		return "", ErrNoSecretKey
	}
	if enc == "" {
		return "", nil
	}
	b, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", errors.New("assistant: 密钥密文不是合法 base64")
	}
	if len(b) < s.aead.NonceSize() {
		return "", errors.New("assistant: 密钥密文长度不合法")
	}
	plain, err := s.aead.Open(nil, b[:s.aead.NonceSize()], b[s.aead.NonceSize():], nil)
	if err != nil {
		return "", errors.New("assistant: 密钥解密失败")
	}
	return string(plain), nil
}

// Mask 只回显前 3 位与后 4 位；短 key 全遮。
func Mask(plain string) string {
	r := []rune(plain)
	if len(r) < 12 {
		return "****"
	}
	return string(r[:3]) + "****" + string(r[len(r)-4:])
}
