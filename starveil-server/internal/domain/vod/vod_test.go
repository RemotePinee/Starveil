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
