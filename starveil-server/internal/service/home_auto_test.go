package service

import (
	"context"
	"sync"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/home"
	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// fakeHomeAutoRepo 只实现自动切片用到的方法（嵌入接口，漏实现会 nil panic 当场暴露）。
// 服务层现在并发按分类取候选，fake 的记录字段要加锁。
type fakeHomeAutoRepo struct {
	HomeReader
	tops     []int
	promoted []int
	items    map[int][]vod.Item
	blocks   []home.Block

	mu          sync.Mutex
	askedTops   []int
	lastExclude []int
	lastCats    []int
	lastMode    string
	calls       int
}

func (f *fakeHomeAutoRepo) Settings(context.Context) (map[string]string, error) {
	return map[string]string{"shortplay_type_id": "10,11", "filter_type_id": "126"}, nil
}

func (f *fakeHomeAutoRepo) Blocks(context.Context, home.Slot, int, int) ([]home.Block, error) {
	return f.blocks, nil
}

func (f *fakeHomeAutoRepo) TopCategoryIDs(context.Context) ([]int, error) { return f.tops, nil }

func (f *fakeHomeAutoRepo) PromotedVodIDs(context.Context, []string) ([]int, error) {
	return f.promoted, nil
}

func (f *fakeHomeAutoRepo) AutoSpotlight(
	_ context.Context, topID, _ int, mode string, excludeCats, excludeVods []int,
) ([]vod.Item, error) {
	f.mu.Lock()
	f.calls++
	f.lastMode = mode
	f.askedTops = append(f.askedTops, topID)
	f.lastExclude = excludeVods
	f.lastCats = excludeCats
	f.mu.Unlock()
	return f.items[topID], nil
}

func newAutoRepo() *fakeHomeAutoRepo {
	items := func(ids ...int) []vod.Item {
		out := make([]vod.Item, 0, len(ids))
		for _, id := range ids {
			out = append(out, vod.Item{ID: id})
		}
		return out
	}
	return &fakeHomeAutoRepo{
		tops:     []int{4, 5, 6, 10, 11, 126},
		promoted: []int{9001, 9002},
		items: map[int][]vod.Item{
			4: items(41, 42, 43),
			5: items(51, 52, 53),
			6: items(61, 62, 63),
		},
	}
}

// TestSpotlightAutoHotSlicesByCategory 未配置热度榜时：按一级分类轮转，短剧/预告整体不参与。
func TestSpotlightAutoHotSlicesByCategory(t *testing.T) {
	repo := newAutoRepo()
	svc := NewHomeService(repo)

	sp, err := svc.Spotlight(context.Background(), home.SlotHot, 0)
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if sp.Title != "热度榜" || len(sp.Vods) != 9 {
		t.Fatalf("标题/条数不对: title=%q n=%d", sp.Title, len(sp.Vods))
	}
	// 轮转顺序：每轮从 4/5/6 各取一部
	want := []int{41, 51, 61, 42, 52, 62, 43, 53, 63}
	for i, id := range want {
		if sp.Vods[i].ID != id {
			t.Fatalf("第 %d 个应为 %d，实际 %d（顺序 %v）", i, id, sp.Vods[i].ID, idsOf(sp.Vods))
		}
	}
	for _, top := range repo.askedTops {
		if top == 10 || top == 11 || top == 126 {
			t.Fatalf("短剧/预告分类不该参与自动切片，实际问了 %d", top)
		}
	}
	if len(repo.lastCats) != 1 || repo.lastCats[0] != 126 {
		t.Fatalf("叶子排除应只含 126，实际 %v", repo.lastCats)
	}
	if len(repo.lastExclude) != 2 {
		t.Fatalf("应排除轮播/精选已占用的 2 部，实际 %v", repo.lastExclude)
	}
}

// TestSpotlightAutoGuessAvoidsHot 猜你喜欢要避开热度榜已经选中的片，避免两排重复。
func TestSpotlightAutoGuessAvoidsHot(t *testing.T) {
	repo := newAutoRepo()
	svc := NewHomeService(repo)

	if _, err := svc.Spotlight(context.Background(), home.SlotHot, 0); err != nil {
		t.Fatalf("热度榜失败: %v", err)
	}
	hotExcludes := len(repo.lastExclude)
	if _, err := svc.Spotlight(context.Background(), home.SlotGuess, 0); err != nil {
		t.Fatalf("猜你喜欢失败: %v", err)
	}
	if repo.lastMode != "guess" {
		t.Fatalf("猜你喜欢应走 guess 排序，实际 %q", repo.lastMode)
	}
	// 运营位 2 部 + 热度榜 9 部
	if len(repo.lastExclude) != hotExcludes+9 {
		t.Fatalf("猜你喜欢应额外排除热度榜 9 部，实际 %v", repo.lastExclude)
	}
}

// TestSpotlightConfiguredBeatsAuto 后台配了卡片位就以配置为准，不再算自动切片。
func TestSpotlightConfiguredBeatsAuto(t *testing.T) {
	repo := newAutoRepo()
	repo.blocks = []home.Block{{
		ID:    7,
		Title: "编辑过的热度榜",
		Vods:  []vod.Item{{ID: 41}},
	}}
	svc := NewHomeService(repo)

	sp, err := svc.Spotlight(context.Background(), home.SlotHot, 0)
	if err != nil {
		t.Fatalf("不应报错: %v", err)
	}
	if sp.Title != "编辑过的热度榜" || len(sp.Vods) != 1 {
		t.Fatalf("应返回配置内容，实际 %q %v", sp.Title, idsOf(sp.Vods))
	}
	if repo.calls != 0 {
		t.Fatalf("配了卡片位就不该再查自动切片，实际调用 %d 次", repo.calls)
	}
}

func idsOf(items []vod.Item) []int {
	out := make([]int, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}
