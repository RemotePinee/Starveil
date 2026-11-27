package collect

import (
	"errors"
	"strings"
	"testing"
)

// 一条超长字段不该把整批采集打断：Convert 必须按列宽截断，
// 而不是把原样长度交给 MySQL（线上就是这么停在 5515 部的）。
func TestConvertClipsOverlongFields(t *testing.T) {
	long := strings.Repeat("国", 300)
	got, err := Convert(SourceItem{
		VodName:    "正常片名",
		VodLang:    long,
		VodArea:    long,
		VodClass:   long,
		VodRemarks: long,
		VodSub:     long,
	})
	if err != nil {
		t.Fatalf("Convert 失败: %v", err)
	}

	cases := []struct {
		name string
		val  string
		max  int
	}{
		{"lang", got.Lang, maxLang},
		{"area", got.Area, maxArea},
		{"class", got.Class, maxClass},
		{"remarks", got.Remarks, maxRemarks},
		{"sub_name", got.SubName, maxSubName},
	}
	for _, c := range cases {
		if n := len([]rune(c.val)); n != c.max {
			t.Errorf("%s 截断后应为 %d 个字符，得到 %d", c.name, c.max, n)
		}
	}
}

// 按 rune 截断：不能切出半个汉字。
func TestClipKeepsValidRunes(t *testing.T) {
	got := clip("  国漫测试  ", 2)
	if got != "国漫" {
		t.Fatalf("期望「国漫」，得到 %q", got)
	}
	if got := clip("短", 10); got != "短" {
		t.Fatalf("未超长时应原样返回，得到 %q", got)
	}
	if got := clip("  a  ", 0); got != "a" {
		t.Fatalf("max<=0 时只 Trim，得到 %q", got)
	}
}

// 只跳过"这一条数据有问题"的错误；死锁属于并发冲突，必须交给重试而不是跳过。
func TestIsSkippableRowError(t *testing.T) {
	skip := []string{
		"mysql: 新增影片失败: Error 1406 (22001): Data too long for column 'lang' at row 1",
		"Error 1366 (HY000): Incorrect string value",
		"Error 1264 (22003): Out of range value",
	}
	for _, msg := range skip {
		if !isSkippableRowError(errors.New(msg)) {
			t.Errorf("应跳过: %s", msg)
		}
	}
	if isSkippableRowError(errors.New("Error 1213 (40001): Deadlock found")) {
		t.Fatal("死锁不该被当成脏数据跳过")
	}
}
