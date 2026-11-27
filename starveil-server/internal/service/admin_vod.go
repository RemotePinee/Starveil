package service

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// AdminVodReader 是后台选片所需的只读契约。
type AdminVodReader interface {
	List(ctx context.Context, f vod.Filter) ([]vod.Item, int, error)
	ByIDs(ctx context.Context, ids []int) ([]vod.Item, error)
}

type adminVodPageReader interface {
	ListPage(ctx context.Context, f vod.Filter) ([]vod.Item, error)
}

type adminVodSearchKey struct {
	categoryID int
	limit      int
}

const (
	adminVodSearchCacheTTL = 15 * time.Second
	adminVodSearchTimeout  = 10 * time.Second
	adminVodSearchMaxItems = 32
)

// AdminVodService 供后台选片（给专区加影片、给卡片位挑片、预览回显）。
//
// 复用客户端那套列表查询，不另写筛选 SQL：语义必须和前台一致，
// 否则"运营在后台看到的列表"和"用户在 App 里看到的"会对不上。
type AdminVodService struct {
	repo        AdminVodReader
	browseCache *ttlCache[adminVodSearchKey, []vod.Item]
}

// NewAdminVodService 构造服务。
func NewAdminVodService(repo AdminVodReader) *AdminVodService {
	return &AdminVodService{
		repo: repo,
		browseCache: newBoundedTTLCache[adminVodSearchKey, []vod.Item](
			adminVodSearchCacheTTL, adminVodSearchTimeout, adminVodSearchMaxItems, time.Now,
		),
	}
}

// Invalidate 清空后台选片默认推荐缓存。
func (s *AdminVodService) Invalidate() {
	if s != nil {
		s.browseCache.invalidateAll()
	}
}

// Search 支持三种取片方式：
//   - ids 非空：按 id 精确取（预览回显专区里的影片）
//   - keyword 非空：按名称模糊搜索（选片）
//   - 都为空：按热度返回一页（默认推荐）
func (s *AdminVodService) Search(
	ctx context.Context, keyword string, categoryID int, ids []int, limit int,
) ([]vod.Item, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	if len(ids) > 0 {
		if len(ids) > 50 {
			ids = ids[:50]
		}
		items, err := s.repo.ByIDs(ctx, ids)
		if err != nil {
			return nil, fmt.Errorf("service: 按 id 取片失败: %w", err)
		}
		return items, nil
	}

	if keyword == "" {
		items, err := s.browseCache.getStale(ctx, adminVodSearchKey{categoryID: categoryID, limit: limit},
			func(c context.Context) ([]vod.Item, error) {
				return s.fetchPage(c, "", categoryID, limit)
			})
		if err != nil {
			return nil, fmt.Errorf("service: 选片搜索失败: %w", err)
		}
		return slices.Clone(items), nil
	}
	items, err := s.fetchPage(ctx, keyword, categoryID, limit)
	if err != nil {
		return nil, fmt.Errorf("service: 选片搜索失败: %w", err)
	}
	return items, nil
}

func (s *AdminVodService) fetchPage(
	ctx context.Context, keyword string, categoryID, limit int,
) ([]vod.Item, error) {
	f := vod.Filter{
		Keyword:    keyword,
		CategoryID: categoryID,
		Page:       1,
		Limit:      limit,
		Order:      vod.OrderHits,
	}.Normalized()
	if pr, ok := s.repo.(adminVodPageReader); ok {
		return pr.ListPage(ctx, f)
	}
	items, _, err := s.repo.List(ctx, f)
	return items, err
}
