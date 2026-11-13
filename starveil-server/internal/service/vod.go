// Package service 承载业务编排：夹取参数、组合多次读取、把仓库错误翻译成业务结果。
package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 相关推荐条数边界：客户端默认传 10，服务端再兜一层。
const (
	defaultRelated = 10
	maxRelated     = 20
)

// VodReader 是内容读取的抽象，便于 handler 测试注入假实现。
type VodReader interface {
	List(ctx context.Context, f vod.Filter) ([]vod.Item, int, error)
	Detail(ctx context.Context, id int, relLimit int) (vod.Detail, error)
	Categories(ctx context.Context) ([]vod.Category, error)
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
	repo VodReader
}

// NewVodService 构造服务。
func NewVodService(repo VodReader) *VodService { return &VodService{repo: repo} }

// List 返回一页影片。
func (s *VodService) List(ctx context.Context, f vod.Filter) (Page, error) {
	normalized := f.Normalized()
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

// Categories 返回分类树。
func (s *VodService) Categories(ctx context.Context) ([]vod.Category, error) {
	out, err := s.repo.Categories(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 分类失败: %w", err)
	}
	return out, nil
}
