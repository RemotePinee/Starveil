package kb

import (
	"strings"
	"testing"
)

// 语料按 Diátaxis 分两类：howto（怎么做）与 reference（字段字典，自动生成）。
// 没有 kind 的默认当 howto；reference 必须存在，否则模型查设置项时只能猜。
func TestLoadKindAndIndex(t *testing.T) {
	k, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var howto, reference int
	for _, e := range k.entries {
		switch e.Kind {
		case "reference":
			reference++
		case "howto", "":
			howto++
		}
	}
	if howto == 0 || reference == 0 {
		t.Fatalf("语料缺少某一类：howto=%d reference=%d", howto, reference)
	}
	idx := k.Index()
	if !strings.HasPrefix(idx, "# 后台操作手册") {
		t.Fatalf("Index 不符合 llms.txt 结构（H1 开头）: %q", idx[:min(40, len(idx))])
	}
	if !strings.Contains(idx, "- [") || !strings.Contains(idx, "字段语义") {
		t.Fatalf("Index 缺条目或触发说明: %s", idx)
	}
	// 目录要覆盖所有篇：漏一篇模型就不知道那类问题该查什么。
	for _, doc := range []string{"collect", "vod", "trade", "user", "home", "system", "assistant", "settings.generated"} {
		if !strings.Contains(idx, "("+doc+".md)") {
			t.Fatalf("目录缺少 %s: %s", doc, idx)
		}
	}
}

func TestFrontmatter(t *testing.T) {
	meta, body := frontmatter("---\ntitle: 采集\nkind: howto\n---\n\n# 采集\n正文")
	if meta["title"] != "采集" || meta["kind"] != "howto" {
		t.Fatalf("meta = %v", meta)
	}
	if !strings.HasPrefix(body, "\n# 采集") {
		t.Fatalf("body = %q", body)
	}
	// 没有 frontmatter 的旧文件必须原样返回，不能被吃掉首行。
	meta2, body2 := frontmatter("# 标题\n正文")
	if len(meta2) != 0 || body2 != "# 标题\n正文" {
		t.Fatalf("无 frontmatter 时行为变了: %v %q", meta2, body2)
	}
}

// 同文档不该占满结果：limit=3 却只覆盖一篇，等于检索面被一篇挤掉。
func TestSearchDedupesPerDoc(t *testing.T) {
	k, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	hits := k.Search("采集", 3)
	if len(hits) < 2 {
		t.Fatalf("结果太少，无法验证去重: %+v", hits)
	}
	perDoc := map[string]int{}
	for _, h := range hits {
		perDoc[h.Doc]++
	}
	for doc, n := range perDoc {
		if n > maxHitsPerDoc {
			t.Fatalf("%s 出现 %d 次，超过上限 %d", doc, n, maxHitsPerDoc)
		}
	}
}
