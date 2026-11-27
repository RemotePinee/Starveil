package vod

import (
	"slices"
	"testing"
)

func TestRankRelatedPrioritizesRegionAndSeparatesAnimation(t *testing.T) {
	target := RelatedTarget{
		ID:           264532,
		CategoryID:   16,
		ParentID:     4,
		Name:         "老当益壮",
		Area:         "美国",
		Year:         "1993",
		Lang:         "英语",
		ShortPlayIDs: []int{10, 11, 12, 13},
	}

	candidates := []RelatedCandidate{
		{
			Item:     Item{ID: 1, Name: "夏目友人帐第六季", Poster: "https://img/1.jpg", Year: "2017", Area: "日本", CategoryID: 16, Category: "剧情", ParentName: "电影"},
			ParentID: 4,
			Class:    "动画",
			Lang:     "日语",
			Hits:     10,
		},
		{
			Item:     Item{ID: 2, Name: "繁忙期的业务员", Poster: "", Year: "2021", Area: "日本", CategoryID: 16, Category: "剧情", ParentName: "电影"},
			ParentID: 4,
		},
		{
			Item:     Item{ID: 3, Name: "落水姻缘", Poster: "https://img/3.jpg", Backdrop: "https://img/b3.jpg", Year: "1987", Area: "美国", Score: "7.8", CategoryID: 16, Category: "剧情", ParentName: "电影"},
			ParentID: 4,
			Lang:     "英语",
			ScoreNum: 7.8,
		},
		{
			Item:     Item{ID: 4, Name: "霸道总裁短剧", Poster: "https://img/4.jpg", Year: "2025", Area: "中国大陆", CategoryID: 10, Category: "红果真人剧"},
			ParentID: 10,
		},
		{
			Item:     Item{ID: 5, Name: "预告片", Poster: "https://img/5.jpg", Year: "2026", Area: "美国", CategoryID: 126, Category: "新片预告"},
			ParentID: 0,
		},
		{
			Item:     Item{ID: 6, Name: "闻香识女人", Poster: "https://img/6.jpg", Year: "1992", Area: "美国", CategoryID: 16, Category: "剧情", ParentName: "电影"},
			ParentID: 4,
			Lang:     "英语",
			ScoreNum: 9.1,
		},
	}

	got := RankRelated(target, candidates, []int{126}, 7)
	gotIDs := make([]int, len(got))
	for i, it := range got {
		gotIDs[i] = it.ID
	}

	// 空封面(2)、短剧(4)、过滤预告分类(5)必须被排除；美剧/英语/相近年份(6, 3)排在日漫(1)前面。
	want := []int{6, 3, 1}
	if !slices.Equal(gotIDs, want) {
		t.Fatalf("RankRelated ids = %v, want %v", gotIDs, want)
	}
}

func TestRankRelatedExcludesSelfAndDeduplicates(t *testing.T) {
	target := RelatedTarget{ID: 100, CategoryID: 22, ParentID: 5, Name: "谷雨", Area: "中国大陆", Year: "2025", Director: "李路", Actor: "张颂文,井柏然"}
	cands := []RelatedCandidate{
		{Item: Item{ID: 100, Name: "谷雨", Poster: "https://img/self.jpg", CategoryID: 22}, ParentID: 5},
		{Item: Item{ID: 201, Name: "普通剧", Poster: "https://img/a.jpg", Area: "韩国", Year: "2024", CategoryID: 22}, ParentID: 5},
		{Item: Item{ID: 202, Name: "狂飙", Poster: "https://img/b.jpg", Area: "中国大陆", Year: "2023", CategoryID: 22}, ParentID: 5, Actor: "张颂文"},
		{Item: Item{ID: 202, Name: "狂飙", Poster: "https://img/b.jpg", Area: "中国大陆", Year: "2023", CategoryID: 22}, ParentID: 5, Actor: "张颂文"},
	}

	got := RankRelated(target, cands, nil, 5)
	if len(got) != 2 || got[0].ID != 202 || got[1].ID != 201 {
		t.Fatalf("unexpected ranked items: %+v", got)
	}
}
