package mysql

import (
	"regexp"
	"testing"
)

// TestRandomCardCodeShape 钉住单码卡密的形状：16 字符大写 Base32，80 bit 熵。
// 长度或字符集一改，用户的输入规范化与后台展示都要跟着改。
func TestRandomCardCodeShape(t *testing.T) {
	pattern := regexp.MustCompile(`^[A-Z2-7]{16}$`)
	seen := make(map[string]struct{}, 100)
	for range 100 {
		code, err := randomCardCode()
		if err != nil {
			t.Fatalf("生成卡密失败: %v", err)
		}
		if !pattern.MatchString(code) {
			t.Fatalf("卡密形状不对: %q", code)
		}
		if _, dup := seen[code]; dup {
			t.Fatalf("100 次生成出现重复: %q", code)
		}
		seen[code] = struct{}{}
	}
}
