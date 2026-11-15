package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 后台目录类：分类、会员组、弹幕、评论审核。

// AdminCatalogRepo 是目录类读写契约。
type AdminCatalogRepo interface {
	AdminListCategories(ctx context.Context) ([]mysql.CategoryRow, error)
	AdminSaveCategory(ctx context.Context, c mysql.CategoryRow) (int, error)
	AdminDeleteCategory(ctx context.Context, id int) error

	AdminListGroups(ctx context.Context) ([]mysql.GroupAdminRow, error)
	AdminSaveGroup(ctx context.Context, g mysql.GroupAdminRow) (int, error)
	AdminDeleteGroup(ctx context.Context, id int) error

	AdminListDanmaku(ctx context.Context, vodID, status int) ([]mysql.DanmakuAdminRow, error)
	AdminSetDanmakuStatus(ctx context.Context, id, status int) error
	AdminDeleteDanmaku(ctx context.Context, id int) error

	AdminListComments(ctx context.Context, status string, limit int) ([]mysql.CommentAdminRow, error)
	AdminSetCommentStatus(ctx context.Context, id int64, status string) error
	AdminDeleteComment(ctx context.Context, id int64) error

	AdminListGbook(ctx context.Context, status string, limit int) ([]mysql.GbookAdminRow, error)
	AdminSetGbookStatus(ctx context.Context, id int64, status string) error
	AdminDeleteGbook(ctx context.Context, id int64) error
}

// AdminCatalogService 承载目录类校验。
type AdminCatalogService struct {
	repo AdminCatalogRepo
}

// NewAdminCatalogService 构造服务。
func NewAdminCatalogService(repo AdminCatalogRepo) *AdminCatalogService {
	return &AdminCatalogService{repo: repo}
}

// Categories 返回分类列表。
func (s *AdminCatalogService) Categories(ctx context.Context) ([]mysql.CategoryRow, error) {
	out, err := s.repo.AdminListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 分类列表失败: %w", err)
	}
	return out, nil
}

// SaveCategory 保存分类。
func (s *AdminCatalogService) SaveCategory(ctx context.Context, c mysql.CategoryRow) (int, error) {
	if strings.TrimSpace(c.Name) == "" {
		return 0, fmt.Errorf("service: 分类名不能为空")
	}
	id, err := s.repo.AdminSaveCategory(ctx, c)
	if err != nil {
		return 0, fmt.Errorf("service: 保存分类失败: %w", err)
	}
	return id, nil
}

// DeleteCategory 删除分类。
func (s *AdminCatalogService) DeleteCategory(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法分类 id")
	}
	if err := s.repo.AdminDeleteCategory(ctx, id); err != nil {
		return fmt.Errorf("service: 删除分类失败: %w", err)
	}
	return nil
}

// Groups 返回会员组。
func (s *AdminCatalogService) Groups(ctx context.Context) ([]mysql.GroupAdminRow, error) {
	out, err := s.repo.AdminListGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 会员组列表失败: %w", err)
	}
	return out, nil
}

// SaveGroup 保存会员组。
func (s *AdminCatalogService) SaveGroup(ctx context.Context, g mysql.GroupAdminRow) (int, error) {
	if strings.TrimSpace(g.Name) == "" {
		return 0, fmt.Errorf("service: 会员组名不能为空")
	}
	if err := validateStatus(g.Status); err != nil {
		return 0, err
	}
	id, err := s.repo.AdminSaveGroup(ctx, g)
	if err != nil {
		return 0, fmt.Errorf("service: 保存会员组失败: %w", err)
	}
	return id, nil
}

// DeleteGroup 删除会员组。
func (s *AdminCatalogService) DeleteGroup(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法会员组 id")
	}
	if err := s.repo.AdminDeleteGroup(ctx, id); err != nil {
		return fmt.Errorf("service: 删除会员组失败: %w", err)
	}
	return nil
}

// Danmaku 返回弹幕审核列表。
func (s *AdminCatalogService) Danmaku(ctx context.Context, vodID, status int) ([]mysql.DanmakuAdminRow, error) {
	out, err := s.repo.AdminListDanmaku(ctx, vodID, status)
	if err != nil {
		return nil, fmt.Errorf("service: 弹幕列表失败: %w", err)
	}
	return out, nil
}

// SetDanmakuStatus 审核弹幕。
func (s *AdminCatalogService) SetDanmakuStatus(ctx context.Context, id, status int) error {
	if id <= 0 || (status != 0 && status != 1) {
		return fmt.Errorf("service: 非法弹幕参数")
	}
	return s.repo.AdminSetDanmakuStatus(ctx, id, status)
}

// DeleteDanmaku 删除弹幕。
func (s *AdminCatalogService) DeleteDanmaku(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法弹幕 id")
	}
	return s.repo.AdminDeleteDanmaku(ctx, id)
}

// Comments 返回评论审核列表。
func (s *AdminCatalogService) Comments(ctx context.Context, status string, limit int) ([]mysql.CommentAdminRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	out, err := s.repo.AdminListComments(ctx, status, limit)
	if err != nil {
		return nil, fmt.Errorf("service: 评论列表失败: %w", err)
	}
	return out, nil
}

// SetCommentStatus 审核评论。
func (s *AdminCatalogService) SetCommentStatus(ctx context.Context, id int64, status string) error {
	switch status {
	case "published", "pending", "rejected":
	default:
		return fmt.Errorf("service: 非法评论状态 %q", status)
	}
	if id <= 0 {
		return fmt.Errorf("service: 非法评论 id")
	}
	return s.repo.AdminSetCommentStatus(ctx, id, status)
}

// DeleteComment 删除评论。
func (s *AdminCatalogService) DeleteComment(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法评论 id")
	}
	return s.repo.AdminDeleteComment(ctx, id)
}

// Gbook 留言审核列表。
func (s *AdminCatalogService) Gbook(ctx context.Context, status string, limit int) ([]mysql.GbookAdminRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	out, err := s.repo.AdminListGbook(ctx, status, limit)
	if err != nil {
		return nil, fmt.Errorf("service: 留言列表失败: %w", err)
	}
	return out, nil
}

// SetGbookStatus 审核留言。
func (s *AdminCatalogService) SetGbookStatus(ctx context.Context, id int64, status string) error {
	switch status {
	case "published", "pending", "rejected":
	default:
		return fmt.Errorf("service: 非法留言状态 %q", status)
	}
	return s.repo.AdminSetGbookStatus(ctx, id, status)
}

// DeleteGbook 删除留言。
func (s *AdminCatalogService) DeleteGbook(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法留言 id")
	}
	return s.repo.AdminDeleteGbook(ctx, id)
}
