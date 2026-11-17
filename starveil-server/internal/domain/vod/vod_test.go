package vod

import "testing"

func TestFilterNormalizedClampsPaging(t *testing.T) {
	cases := []struct {
		in                  Filter
		wantPage, wantLimit int
	}{
		{Filter{}, 1, DefaultLimit},
		{Filter{Page: -3, Limit: -1}, 1, DefaultLimit},
		{Filter{Page: 2, Limit: 999}, 2, MaxLimit},
		{Filter{Page: 5, Limit: 30}, 5, 30},
	}
	for _, c := range cases {
		got := c.in.Normalized()
		if got.Page != c.wantPage || got.Limit != c.wantLimit {
			t.Fatalf("%+v → page=%d limit=%d，期望 %d/%d", c.in, got.Page, got.Limit, c.wantPage, c.wantLimit)
		}
	}
}

func TestFilterNormalizedTrimsAndDedupes(t *testing.T) {
	got := Filter{
		Keyword: "  谷雨  ",
		TypeIDs: []int{3, 0, -1, 3, 4},
		Area:    " 大陆 ",
	}.Normalized()

	if got.Keyword != "谷雨" || got.Area != "大陆" {
		t.Fatalf("首尾空白未裁剪: %+v", got)
	}
	if len(got.TypeIDs) != 2 || got.TypeIDs[0] != 3 || got.TypeIDs[1] != 4 {
		t.Fatalf("TypeIDs 应去重且丢非正数: %+v", got.TypeIDs)
	}
}

func TestFilterKeywordIsLengthLimited(t *testing.T) {
	long := ""
	for i := 0; i < MaxKeyword+20; i++ {
		long += "a"
	}
	if got := (Filter{Keyword: long}).Normalized().Keyword; len(got) != MaxKeyword {
		t.Fatalf("关键词应截到 %d，实际 %d", MaxKeyword, len(got))
	}
}

func TestOrderValidRejectsArbitraryStrings(t *testing.T) {
	for _, ok := range []Order{OrderNewest, OrderHits, OrderScore} {
		if !ok.Valid() {
			t.Fatalf("%q 应为合法排序", ok)
		}
	}
	// 领域层只判断语义合法性；拼 SQL 是 repo 的事，这里确保任意串不会被当成已知值。
	for _, bad := range []Order{"", "id; DROP TABLE vod", "HITS", "hits desc"} {
		if bad.Valid() {
			t.Fatalf("%q 不应被判定为合法排序", bad)
		}
	}
}

func TestOffset(t *testing.T) {
	if got := (Filter{Page: 3, Limit: 20}).Offset(); got != 40 {
		t.Fatalf("offset 计算错误: %d", got)
	}
}

func TestExpandCategories(t *testing.T) {
	// 河马(1) ┬ 甜宠(2)
	//         ├ 都市(3) ┬ 豪门(4)
	//         └ 逆袭(5)
	tree := []Category{
		{ID: 1, ParentID: 0}, {ID: 2, ParentID: 1}, {ID: 3, ParentID: 1},
		{ID: 4, ParentID: 3}, {ID: 5, ParentID: 1}, {ID: 9, ParentID: 0},
	}

	t.Run("父分类包含所有后代", func(t *testing.T) {
		got := ExpandCategories(tree, 1)
		want := map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true}
		if len(got) != len(want) {
			t.Fatalf("got %v, want 5 项", got)
		}
		for _, id := range got {
			if !want[id] {
				t.Errorf("多出 id %d", id)
			}
		}
	})

	t.Run("孙分类也能顺藤摸到", func(t *testing.T) {
		got := ExpandCategories(tree, 3)
		if len(got) != 2 || got[0] != 3 || got[1] != 4 {
			t.Fatalf("got %v, want [3 4]", got)
		}
	})

	t.Run("叶子只有自己", func(t *testing.T) {
		got := ExpandCategories(tree, 4)
		if len(got) != 1 || got[0] != 4 {
			t.Fatalf("got %v, want [4]", got)
		}
	})

	t.Run("不存在的 id 返回 nil", func(t *testing.T) {
		if got := ExpandCategories(tree, 99); got != nil {
			t.Fatalf("got %v, want nil", got)
		}
	})

	t.Run("空树与非正 id", func(t *testing.T) {
		if got := ExpandCategories(nil, 1); got != nil {
			t.Errorf("空树 got %v", got)
		}
		if got := ExpandCategories(tree, 0); got != nil {
			t.Errorf("id=0 got %v", got)
		}
	})
}
