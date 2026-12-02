package kb

import (
	"strings"
	"testing"
)

func TestLoadAndSearch(t *testing.T) {
	k, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(k.entries) == 0 {
		t.Fatal("知识库为空，data/*.md 没被打包")
	}

	cases := []struct {
		query string
		want  string // 期望命中的小节标题包含这个子串
	}{
		{"怎么添加采集源", "采集源"},
		{"卡密怎么作废", "卡密"},
		{"会员套餐价格", "会员套餐"},
		{"模型密钥怎么配", "模型接入"},
	}
	for _, c := range cases {
		hits := k.Search(c.query, 3)
		if len(hits) == 0 {
			t.Fatalf("查询 %q 没有命中", c.query)
		}
		found := false
		for _, h := range hits {
			if strings.Contains(h.Section, c.want) || strings.Contains(h.Title, c.want) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("查询 %q 的前 3 条里没有 %q：%+v", c.query, c.want, hits)
		}
	}
}

func TestSearchEmpty(t *testing.T) {
	k, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := k.Search("", 3); len(got) != 0 {
		t.Fatalf("空查询应返回空，got %d", len(got))
	}
	if got := k.Search("   ", 3); len(got) != 0 {
		t.Fatalf("空白查询应返回空，got %d", len(got))
	}
	// 无关查询不 panic，可以返回空
	_ = k.Search("zzzz-not-in-kb", 3)
}

func TestGrams(t *testing.T) {
	got := grams("采集源 add")
	want := map[string]bool{"采集": true, "集源": true, "add": true}
	for _, g := range got {
		delete(want, g)
	}
	if len(want) != 0 {
		t.Fatalf("缺少 gram: %v (got %v)", want, got)
	}
}
