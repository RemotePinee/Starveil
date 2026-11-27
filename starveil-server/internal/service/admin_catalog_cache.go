package service

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

const (
	adminCategoryCacheTTL = 30 * time.Second
	adminCategoryTimeout  = 15 * time.Second
)

type adminCategoryCache struct {
	all  *ttlCache[struct{}, []mysql.CategoryRow]
	lite *ttlCache[struct{}, []mysql.CategoryRow]
}

// AdminCategoryLiteRepo 是分类表只读无计数快速查询的可选能力，供各种下拉选择器使用。
type AdminCategoryLiteRepo interface {
	AdminListCategoriesLite(ctx context.Context) ([]mysql.CategoryRow, error)
}

func newAdminCategoryCache() *adminCategoryCache {
	return &adminCategoryCache{
		all:  newTTLCache[struct{}, []mysql.CategoryRow](adminCategoryCacheTTL, adminCategoryTimeout, time.Now),
		lite: newTTLCache[struct{}, []mysql.CategoryRow](adminCategoryCacheTTL, adminCategoryTimeout, time.Now),
	}
}

func (c *adminCategoryCache) invalidate() {
	if c == nil {
		return
	}
	c.all.invalidateAll()
	c.lite.invalidateAll()
}

// InvalidateCategories 主动清空分类缓存（分类增删改或影片分类变动后调用）。
func (s *AdminCatalogService) InvalidateCategories() {
	if s != nil {
		s.catCache.invalidate()
	}
}

// Warm 在服务启动期后台预热分类列表缓存（含各分类影片数）。
func (s *AdminCatalogService) Warm(ctx context.Context) {
	if s == nil {
		return
	}
	_, _ = s.Categories(ctx)
	_, _ = s.CategoriesLite(ctx)
}

func (s *AdminCatalogService) cachedCategories(ctx context.Context) ([]mysql.CategoryRow, error) {
	out, err := s.catCache.all.getStale(ctx, struct{}{}, func(c context.Context) ([]mysql.CategoryRow, error) {
		rows, err := s.repo.AdminListCategories(c)
		if err != nil {
			return nil, fmt.Errorf("service: 分类列表失败: %w", err)
		}
		return rows, nil
	})
	if err != nil {
		return nil, err
	}
	return slices.Clone(out), nil
}

// CategoriesLite 返回不含 vod_count 的分类列表，不触碰 31 万行 vod 表，供各页下拉选框秒开。
func (s *AdminCatalogService) CategoriesLite(ctx context.Context) ([]mysql.CategoryRow, error) {
	liteRepo, ok := s.repo.(AdminCategoryLiteRepo)
	if !ok {
		return s.Categories(ctx)
	}
	out, err := s.catCache.lite.getStale(ctx, struct{}{}, func(c context.Context) ([]mysql.CategoryRow, error) {
		rows, err := liteRepo.AdminListCategoriesLite(c)
		if err != nil {
			return nil, fmt.Errorf("service: 分类列表失败: %w", err)
		}
		return rows, nil
	})
	if err != nil {
		return nil, err
	}
	return slices.Clone(out), nil
}
