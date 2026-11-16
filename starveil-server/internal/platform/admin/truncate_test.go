package admin

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// TestTruncateKeepsUTF8Valid 是"按字节截断切坏中文/emoji"的回归用例。
//
// 目标列是 VARCHAR(255)，MySQL 按**字符**计数，所以这里也必须按字符截；
// s[:n] 会把多字节字符拦腰切开，落库得到无效 UTF-8（客户端展示成乱码方块）。
func TestTruncateKeepsUTF8Valid(t *testing.T) {
	cn := strings.Repeat("字", 10) // 10 字符 / 30 字节
	got := truncate(cn, 4)
	if !utf8.ValidString(got) {
		t.Fatalf("截断结果不是合法 UTF-8: %q", got)
	}
	if n := utf8.RuneCountInString(got); n != 4 {
		t.Fatalf("期望 4 个字符，实际 %d", n)
	}
	if utf8.RuneCountInString(truncate("Mozilla/5.0 🚀 emoji", 8)) != 8 {
		t.Fatal("含 emoji 的 UA 截断后字符数不对")
	}
}

func TestTruncateShortAndEmptyBounds(t *testing.T) {
	if got := truncate("abc", 5); got != "abc" {
		t.Fatalf("不足长度应原样返回，实际 %q", got)
	}
	if got := truncate("abc", 3); got != "abc" {
		t.Fatalf("恰好长度应原样返回，实际 %q", got)
	}
	if got := truncate("abc", 0); got != "" {
		t.Fatalf("n=0 应返回空串，实际 %q", got)
	}
	if got := truncate("abc", -1); got != "" {
		t.Fatalf("n<0 应返回空串而不是 panic，实际 %q", got)
	}
}
