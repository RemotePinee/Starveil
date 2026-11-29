package service

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

type vodCountKey struct {
	categoryID int
	status     string
}

type adminLatestKey struct {
	sort  string
	limit int
}

type adminRegionsSnapshot struct {
	list  []mysql.RegionCount
	total int
}

type adminVodCounter interface {
	AdminCountVods(ctx context.Context, categoryID int, status string) (int, error)
}

const (
	vodCountCacheTTL      = 15 * time.Second
	vodCountCacheMaxItems = 128
)

type adminManageCaches struct {
	ordersTrend *ttlCache[int, []mysql.OrderTrendPoint]
	regions     *ttlCache[struct{}, adminRegionsSnapshot]
	vodCount    *ttlCache[vodCountKey, int]
	latestVods  *ttlCache[adminLatestKey, []mysql.AdminVodRow]
}

func newAdminManageCaches(clock func() time.Time) adminManageCaches {
	return adminManageCaches{
		ordersTrend: newTTLCache[int, []mysql.OrderTrendPoint](overviewCacheTTL, overviewQueryTimeout, clock),
		regions:     newTTLCache[struct{}, adminRegionsSnapshot](overviewCacheTTL, overviewQueryTimeout, clock),
		vodCount:    newBoundedTTLCache[vodCountKey, int](vodCountCacheTTL, overviewQueryTimeout, vodCountCacheMaxItems, clock),
		latestVods:  newBoundedTTLCache[adminLatestKey, []mysql.AdminVodRow](vodCountCacheTTL, overviewQueryTimeout, 8, clock),
	}
}

func (c adminManageCaches) invalidateContent() {
	c.vodCount.invalidateAll()
	c.latestVods.invalidateAll()
}

// InvalidateContentCaches 在后台改分类/上下架/删除影片或分类后主动失效统计与列表缓存。
func (s *AdminManageService) InvalidateContentCaches() {
	if s == nil {
		return
	}
	s.overviewCache.invalidateAll()
	s.trendCache.invalidateAll()
	s.caches.invalidateContent()
}

// Warm 在服务启动后台预热概览统计、趋势与地区分布，避免首个后台请求承受冷查询延迟。
func (s *AdminManageService) Warm(ctx context.Context) {
	if s == nil {
		return
	}
	_, _ = s.Overview(ctx)
	_, _ = s.Trend(ctx, 14)
	_, _ = s.OrdersTrend(ctx, 7)
	_, _, _ = s.Regions(ctx)
	_, _, _ = s.Vods(ctx, mysql.AdminVodFilter{Page: 1, Limit: 10, Sort: "created", SkipTotal: true})
	_, _, _ = s.Vods(ctx, mysql.AdminVodFilter{Page: 1, Limit: 20})
}

func (s *AdminManageService) listVodsFast(ctx context.Context, f mysql.AdminVodFilter) ([]mysql.AdminVodRow, int, error) {
	// 概览页「最近入库」只取第 1 页无筛选的固定卡片墙且明确跳过 COUNT(*)：走 15s SWR 缓存，防止 3s 轮询反复扫片库。
	if f.SkipTotal && f.Keyword == "" && f.CategoryID == 0 && f.Status == "" &&
		f.Page == 1 && (f.Sort == "created" || f.Sort == "") {
		list, err := s.caches.latestVods.getStale(ctx, adminLatestKey{sort: f.Sort, limit: f.Limit},
			func(c context.Context) ([]mysql.AdminVodRow, error) {
				rows, _, err := s.repo.AdminListVods(c, f)
				return rows, err
			})
		if err != nil {
			return nil, 0, fmt.Errorf("service: 片库查询失败: %w", err)
		}
		return slices.Clone(list), 0, nil
	}

	// 无关键词翻页时总条数不随 page 变化：拆出 COUNT(*) 并走 15s 缓存，翻页/切页不再重扫 31 万行。
	if !f.SkipTotal && f.Keyword == "" { //nolint:nestif // 缓存分支与统计开关耦合，拆开可读性更差
		if counter, ok := s.repo.(adminVodCounter); ok {
			key := vodCountKey{categoryID: f.CategoryID, status: f.Status}
			total, err := s.caches.vodCount.get(ctx, key, func(c context.Context) (int, error) {
				return counter.AdminCountVods(c, f.CategoryID, f.Status)
			})
			if err != nil {
				return nil, 0, fmt.Errorf("service: 片库查询失败: %w", err)
			}
			pageFilter := f
			pageFilter.SkipTotal = true
			list, _, err := s.repo.AdminListVods(ctx, pageFilter)
			if err != nil {
				return nil, 0, fmt.Errorf("service: 片库查询失败: %w", err)
			}
			return list, total, nil
		}
	}

	list, total, err := s.repo.AdminListVods(ctx, f)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 片库查询失败: %w", err)
	}
	return list, total, nil
}
