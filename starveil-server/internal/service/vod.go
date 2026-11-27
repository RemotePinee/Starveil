// Package service 承载业务编排：夹取参数、组合多次读取、把仓库错误翻译成业务结果。
package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 相关推荐条数边界：桌面 7 列 × 2 行共 14 部 + 失效海报替补，服务端兜底到 20 部。
const (
	defaultRelated = 20
	maxRelated     = 24

	vodCategoriesCacheTTL     = 5 * time.Minute
	vodCategoriesQueryTimeout = 20 * time.Second
	vodListCacheTTL           = 20 * time.Second
	vodListQueryTimeout       = 12 * time.Second
	vodListCacheMaxItems      = 512
)

// VodReader 是内容读取的抽象，便于 handler 测试注入假实现。
type VodReader interface {
	List(ctx context.Context, f vod.Filter) ([]vod.Item, int, error)
	Detail(ctx context.Context, id int, relLimit int) (vod.Detail, error)
	Categories(ctx context.Context) ([]vod.Category, error)
	// CategoryFacets 返回各分类在库内的四维取值分布，给筛选页做兜底候选值。
	CategoryFacets(ctx context.Context) (map[int]vod.CategoryExtend, error)
}

// Page 是列表结果。
type Page struct {
	Items []vod.Item
	Total int
	Page  int
	Limit int
}

// VodService 是内容域服务。
type VodService struct {
	repo            VodReader
	categoriesCache *ttlCache[struct{}, []vod.Category]
	listCache       *ttlCache[string, Page]
}

// NewVodService 构造服务。
func NewVodService(repo VodReader) *VodService {
	return &VodService{
		repo: repo,
		categoriesCache: newTTLCache[struct{}, []vod.Category](
			vodCategoriesCacheTTL, vodCategoriesQueryTimeout, time.Now,
		),
		listCache: newBoundedTTLCache[string, Page](
			vodListCacheTTL, vodListQueryTimeout, vodListCacheMaxItems, time.Now,
		),
	}
}

// List 返回一页影片；无关键词的浏览/筛选走短时 SWR 缓存，避免高频切筛选重复 COUNT(*)。
func (s *VodService) List(ctx context.Context, f vod.Filter) (Page, error) {
	normalized := f.Normalized()
	if normalized.Keyword != "" {
		return s.loadList(ctx, normalized)
	}
	page, err := s.listCache.getStale(ctx, filterCacheKey(normalized), func(c context.Context) (Page, error) {
		return s.loadList(c, normalized)
	})
	if err != nil {
		return Page{}, err
	}
	page.Items = slices.Clone(page.Items)
	return page, nil
}

func (s *VodService) loadList(ctx context.Context, normalized vod.Filter) (Page, error) {
	items, total, err := s.repo.List(ctx, normalized)
	if err != nil {
		return Page{}, fmt.Errorf("service: 列表失败: %w", err)
	}
	return Page{Items: items, Total: total, Page: normalized.Page, Limit: normalized.Limit}, nil
}

// Detail 返回详情；找不到时返回 mysql.ErrNotFound（handler 翻成 404）。
func (s *VodService) Detail(ctx context.Context, id, relLimit int) (vod.Detail, error) {
	if id <= 0 {
		return vod.Detail{}, mysql.ErrNotFound
	}
	limit := relLimit
	if limit <= 0 {
		limit = defaultRelated
	}
	if limit > maxRelated {
		limit = maxRelated
	}
	detail, err := s.repo.Detail(ctx, id, limit)
	if err != nil {
		if errors.Is(err, mysql.ErrNotFound) {
			return vod.Detail{}, mysql.ErrNotFound
		}
		return vod.Detail{}, fmt.Errorf("service: 详情失败: %w", err)
	}
	return detail, nil
}

// Categories 返回分类树，并为每个节点补上筛选页的四维候选值。
//
// 5 分钟 SWR 缓存 + 后台改分类时主动失效，请求路径零毫秒响应。
func (s *VodService) Categories(ctx context.Context) ([]vod.Category, error) {
	out, err := s.categoriesCache.getStale(ctx, struct{}{}, func(c context.Context) ([]vod.Category, error) {
		return s.loadCategories(c)
	})
	if err != nil {
		return nil, err
	}
	return slices.Clone(out), nil
}

func (s *VodService) loadCategories(ctx context.Context) ([]vod.Category, error) {
	out, err := s.repo.Categories(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 分类失败: %w", err)
	}
	facets, err := s.repo.CategoryFacets(ctx)
	if err != nil {
		facets = map[int]vod.CategoryExtend{}
	}
	for i := range out {
		out[i].Extend = facets[out[i].ID].Merge(vod.ParseCategoryExtend(out[i].ExtendFilter))
	}
	return out, nil
}

// InvalidateCategories 在后台增删改分类后清空分类与筛选缓存，立刻生效。
func (s *VodService) InvalidateCategories() {
	if s == nil {
		return
	}
	s.categoriesCache.invalidateAll()
	s.listCache.invalidateAll()
}

// Warm 在启动期预热分类与首屏列表缓存，消除冷启动第一个访问者的等待。
func (s *VodService) Warm(ctx context.Context) {
	if s == nil {
		return
	}
	_, _ = s.Categories(ctx)
	_, _ = s.List(ctx, vod.Filter{Page: 1, Limit: 42})
}

func filterCacheKey(f vod.Filter) string {
	var sb strings.Builder
	sb.Grow(64)
	sb.WriteString(strconv.Itoa(f.CategoryID))
	sb.WriteByte('|')
	writeIntList(&sb, f.TypeIDs)
	sb.WriteByte('|')
	writeIntList(&sb, f.ExcludeCategoryIDs)
	sb.WriteByte('|')
	sb.WriteString(f.Area)
	sb.WriteByte('|')
	sb.WriteString(f.Year)
	sb.WriteByte('|')
	sb.WriteString(f.Lang)
	sb.WriteByte('|')
	sb.WriteString(f.Class)
	sb.WriteByte('|')
	sb.WriteString(string(f.Order))
	sb.WriteByte('|')
	sb.WriteString(strconv.Itoa(f.Page))
	sb.WriteByte('|')
	sb.WriteString(strconv.Itoa(f.Limit))
	return sb.String()
}

func writeIntList(sb *strings.Builder, ids []int) {
	for i, id := range ids {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString(strconv.Itoa(id))
	}
}
