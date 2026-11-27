package service

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type fakeCatalogCacheRepo struct {
	AdminCatalogRepo
	fullCalls atomic.Int32
	liteCalls atomic.Int32
}

func (f *fakeCatalogCacheRepo) AdminListCategories(_ context.Context) ([]mysql.CategoryRow, error) {
	n := int(f.fullCalls.Add(1))
	return []mysql.CategoryRow{{ID: 1, Name: "动漫", Count: n * 10}}, nil
}

func (f *fakeCatalogCacheRepo) AdminListCategoriesLite(_ context.Context) ([]mysql.CategoryRow, error) {
	f.liteCalls.Add(1)
	return []mysql.CategoryRow{{ID: 1, Name: "动漫", Count: 0}}, nil
}

func (f *fakeCatalogCacheRepo) AdminSaveCategory(_ context.Context, _ mysql.CategoryRow) (int, error) {
	return 1, nil
}

func TestCatalogCategoriesCacheAndInvalidation(t *testing.T) {
	repo := &fakeCatalogCacheRepo{}
	svc := NewAdminCatalogService(repo)

	rows1, err := svc.Categories(context.Background())
	if err != nil || len(rows1) != 1 || rows1[0].Count != 10 {
		t.Fatalf("首次查询分类失败: (%+v, %v)", rows1, err)
	}
	rows2, err := svc.Categories(context.Background())
	if err != nil || rows2[0].Count != 10 {
		t.Fatalf("命中缓存失败: (%+v, %v)", rows2, err)
	}
	if repo.fullCalls.Load() != 1 {
		t.Fatalf("分类应走内存缓存，实际查库 %d 次", repo.fullCalls.Load())
	}

	lite, err := svc.CategoriesLite(context.Background())
	if err != nil || len(lite) != 1 || lite[0].Count != 0 {
		t.Fatalf("无计数分类失败: (%+v, %v)", lite, err)
	}
	if _, err := svc.CategoriesLite(context.Background()); err != nil || repo.liteCalls.Load() != 1 {
		t.Fatalf("无计数分类应复用缓存，实际查库 %d 次", repo.liteCalls.Load())
	}

	if _, err := svc.SaveCategory(context.Background(), mysql.CategoryRow{Name: "剧集"}); err != nil {
		t.Fatalf("保存分类失败: %v", err)
	}
	rows3, err := svc.Categories(context.Background())
	if err != nil || rows3[0].Count != 20 {
		t.Fatalf("保存分类后应主动失效并读出最新计数，实际 (%+v, %v)", rows3, err)
	}
}

type fakeAdminVodPageRepo struct {
	listCalls     atomic.Int32
	listPageCalls atomic.Int32
}

func (f *fakeAdminVodPageRepo) List(_ context.Context, _ vod.Filter) ([]vod.Item, int, error) {
	f.listCalls.Add(1)
	return nil, 0, nil
}

func (f *fakeAdminVodPageRepo) ListPage(_ context.Context, flt vod.Filter) ([]vod.Item, error) {
	n := int(f.listPageCalls.Add(1))
	return []vod.Item{{ID: n, Name: "斗破" + flt.Keyword}}, nil
}

func (f *fakeAdminVodPageRepo) ByIDs(_ context.Context, _ []int) ([]vod.Item, error) {
	return nil, nil
}

func TestAdminVodSearchUsesListPageAndCachesEmptyBrowse(t *testing.T) {
	repo := &fakeAdminVodPageRepo{}
	svc := NewAdminVodService(repo)

	a, err := svc.Search(context.Background(), "", 0, nil, 24)
	if err != nil || len(a) != 1 || a[0].ID != 1 {
		t.Fatalf("空词默认浏览失败: (%+v, %v)", a, err)
	}
	b, err := svc.Search(context.Background(), "", 0, nil, 24)
	if err != nil || len(b) != 1 || b[0].ID != 1 {
		t.Fatalf("默认浏览应命中缓存: (%+v, %v)", b, err)
	}
	if repo.listCalls.Load() != 0 || repo.listPageCalls.Load() != 1 {
		t.Fatalf("应走 ListPage 且仅查库 1 次: list=%d listPage=%d", repo.listCalls.Load(), repo.listPageCalls.Load())
	}
	svc.Invalidate()
	c, err := svc.Search(context.Background(), "", 0, nil, 24)
	if err != nil || len(c) != 1 || c[0].ID != 2 {
		t.Fatalf("失效后应刷新: (%+v, %v)", c, err)
	}
}

type fakeManageFastRepo struct {
	AdminManageRepo
	listCalls  atomic.Int32
	countCalls atomic.Int32
	orderCalls atomic.Int32
	regCalls   atomic.Int32
}

func (f *fakeManageFastRepo) AdminListVods(_ context.Context, flt mysql.AdminVodFilter) ([]mysql.AdminVodRow, int, error) {
	n := int(f.listCalls.Add(1))
	return []mysql.AdminVodRow{{ID: flt.Page*100 + n, CategoryID: 6}}, 0, nil
}

func (f *fakeManageFastRepo) AdminCountVods(_ context.Context, _ int, _ string) (int, error) {
	f.countCalls.Add(1)
	return 319169, nil
}

func (f *fakeManageFastRepo) AdminUpdateVod(_ context.Context, _, _ int, _, _, _ string) error {
	return nil
}

func (f *fakeManageFastRepo) AdminOrderTrend(_ context.Context, _ int) ([]mysql.OrderTrendPoint, error) {
	f.orderCalls.Add(1)
	return []mysql.OrderTrendPoint{{Day: "11-27", Orders: 3, Amount: 90}}, nil
}

func (f *fakeManageFastRepo) AdminRegions(_ context.Context) ([]mysql.RegionCount, error) {
	f.regCalls.Add(1)
	return []mysql.RegionCount{{Region: "广东", Count: 5}}, nil
}

func TestAdminManageVodCountSkipTotalAndDashboardCaches(t *testing.T) {
	repo := &fakeManageFastRepo{}
	svc := NewAdminManageService(repo)

	// 连续翻页第 1/2 页，COUNT(*) 只查 1 次
	_, total1, err := svc.Vods(context.Background(), mysql.AdminVodFilter{Page: 1, Limit: 20})
	if err != nil || total1 != 319169 {
		t.Fatalf("第 1 页查询失败: total=%d err=%v", total1, err)
	}
	_, total2, err := svc.Vods(context.Background(), mysql.AdminVodFilter{Page: 2, Limit: 20})
	if err != nil || total2 != 319169 {
		t.Fatalf("第 2 页查询失败: total=%d err=%v", total2, err)
	}
	if repo.countCalls.Load() != 1 || repo.listCalls.Load() != 2 {
		t.Fatalf("翻页应复用总条数缓存: count=%d list=%d", repo.countCalls.Load(), repo.listCalls.Load())
	}

	// UpdateVod 后应失效总条数缓存
	if err := svc.UpdateVod(context.Background(), 10, 6, "published", "", ""); err != nil {
		t.Fatalf("UpdateVod 失败: %v", err)
	}
	_, _, _ = svc.Vods(context.Background(), mysql.AdminVodFilter{Page: 1, Limit: 20})
	if repo.countCalls.Load() != 2 {
		t.Fatalf("改片库后应失效总条数缓存，实际 count=%d", repo.countCalls.Load())
	}

	// SkipTotal 的「最近入库」走 15s SWR 缓存
	_, _, _ = svc.Vods(context.Background(), mysql.AdminVodFilter{Page: 1, Limit: 10, Sort: "created", SkipTotal: true})
	_, _, _ = svc.Vods(context.Background(), mysql.AdminVodFilter{Page: 1, Limit: 10, Sort: "created", SkipTotal: true})
	if repo.listCalls.Load() != 4 {
		t.Fatalf("SkipTotal 最近入库应复用缓存，实际 list=%d", repo.listCalls.Load())
	}

	// OrdersTrend / Regions 缓存合并
	_, _ = svc.OrdersTrend(context.Background(), 7)
	_, _ = svc.OrdersTrend(context.Background(), 7)
	_, _, _ = svc.Regions(context.Background())
	_, _, _ = svc.Regions(context.Background())
	if repo.orderCalls.Load() != 1 || repo.regCalls.Load() != 1 {
		t.Fatalf("订单趋势与地区分布应命中缓存: orders=%d regions=%d", repo.orderCalls.Load(), repo.regCalls.Load())
	}
}
