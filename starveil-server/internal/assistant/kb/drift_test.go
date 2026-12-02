package kb

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// 设置组名以后台 schema 为权威来源；kb 语料漏了任一组，模型就会把用户指到
// 不存在的入口。schema 增删组时这个测试会红，提醒同步 data/*.md。
func TestSystemGroupsMatchSchema(t *testing.T) {
	base := filepath.Join("..", "..", "..", "frontend", "admin", "src", "features", "settings")
	files := []string{
		filepath.Join(base, "schema.ts"),
		filepath.Join(base, "schema", "assistant.ts"),
	}
	re := regexp.MustCompile(`title: '([^']+)'`)
	var groups []string
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Skipf("设置 schema 不在预期位置（测试需从仓库内运行）: %v", err)
		}
		for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
			groups = append(groups, m[1])
		}
	}
	if len(groups) == 0 {
		t.Fatal("schema 里没解析到设置组")
	}
	var corpus strings.Builder
	entries, err := dataFS.ReadDir("data")
	if err != nil {
		t.Fatalf("读语料: %v", err)
	}
	for _, e := range entries {
		b, rerr := dataFS.ReadFile("data/" + e.Name())
		if rerr != nil {
			t.Fatalf("读 %s: %v", e.Name(), rerr)
		}
		corpus.Write(b)
	}
	text := corpus.String()
	for _, g := range groups {
		if !strings.Contains(text, g) {
			t.Errorf("设置组 %q 未出现在知识库语料：在 data/*.md 补一节，否则模型会指错入口", g)
		}
	}
}
