package service

import (
	"context"
	"fmt"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 后台管理类查询：片库分页、订单、提现审核、用户。

// AdminOpsRepo 追加管理方法（与运营域同一个仓库实现）。
type AdminManageRepo interface {
	AdminListVods(ctx context.Context, f mysql.AdminVodFilter) ([]mysql.AdminVodRow, int, error)
	AdminListOrders(ctx context.Context, status string, page, limit int) ([]mysql.AdminOrderRow, int, error)
	AdminSetOrderStatus(ctx context.Context, orderNo, status string, now time.Time) (bool, error)
	AdminOrderTrend(ctx context.Context, days int) ([]mysql.OrderTrendPoint, error)
	ReviewWithdraw(ctx context.Context, id int64, action, remark string) error
	AdminListUsers(ctx context.Context, keyword string, page, limit int) ([]mysql.AdminUserRow, int, error)
	AdminUpdateUser(ctx context.Context, id int64, groupID int, status string) error
	AdminListWithdraws(ctx context.Context, status string, page, limit int) ([]mysql.AdminWithdrawRow, int, error)
	AdminOverview(ctx context.Context) (mysql.AdminOverviewRow, error)
	AdminTrend(ctx context.Context, days int) ([]mysql.TrendPoint, error)
	AdminUserDetail(ctx context.Context, id int64) (mysql.UserDetail, error)
	AdminVodDetail(ctx context.Context, id int) (mysql.VodDetail, error)
	AdminUpdateVod(ctx context.Context, id, categoryID int, status string) error
}

// AdminManageService 承载后台管理查询与审核。
type AdminManageService struct {
	repo AdminManageRepo
}

// NewAdminManageService 构造服务。
func NewAdminManageService(repo AdminManageRepo) *AdminManageService {
	return &AdminManageService{repo: repo}
}

// Vods 分页查片库。
func (s *AdminManageService) Vods(ctx context.Context, f mysql.AdminVodFilter) ([]mysql.AdminVodRow, int, error) {
	if f.Page <= 0 {
		f.Page = 1
	}
	if f.Limit <= 0 || f.Limit > 100 {
		f.Limit = 20
	}
	list, total, err := s.repo.AdminListVods(ctx, f)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 片库查询失败: %w", err)
	}
	return list, total, nil
}

// Orders 分页查订单。
func (s *AdminManageService) Orders(ctx context.Context, status string, page, limit int) ([]mysql.AdminOrderRow, int, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.AdminListOrders(ctx, status, page, limit)
}

// SetOrderStatus 后台改订单状态：paid（标记已支付）/ closed（关闭）。
//
// 只动 pending 的订单；已经处理过的返回 applied=false，由 handler 提示。
func (s *AdminManageService) SetOrderStatus(ctx context.Context, orderNo, status string) (bool, error) {
	if orderNo == "" {
		return false, fmt.Errorf("service: 订单号不能为空")
	}
	switch status {
	case "paid", "closed":
	default:
		return false, fmt.Errorf("service: 非法订单状态 %q", status)
	}
	return s.repo.AdminSetOrderStatus(ctx, orderNo, status, time.Now())
}

// ReviewWithdraw 审核提现。
func (s *AdminManageService) ReviewWithdraw(ctx context.Context, id int64, action, remark string) error {
	switch action {
	case "approve", "reject", "pay":
	default:
		return fmt.Errorf("service: 非法审核动作 %q", action)
	}
	if id <= 0 {
		return fmt.Errorf("service: 非法提现 id")
	}
	if err := s.repo.ReviewWithdraw(ctx, id, action, remark); err != nil {
		return fmt.Errorf("service: 审核提现失败: %w", err)
	}
	return nil
}

// Withdraws 分页查提现申请。
func (s *AdminManageService) Withdraws(
	ctx context.Context, status string, page, limit int,
) ([]mysql.AdminWithdrawRow, int, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.AdminListWithdraws(ctx, status, page, limit)
}

// Users 分页查用户。
func (s *AdminManageService) Users(ctx context.Context, keyword string, page, limit int) ([]mysql.AdminUserRow, int, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.AdminListUsers(ctx, keyword, page, limit)
}

// UpdateUser 改用户组与状态。
func (s *AdminManageService) UpdateUser(ctx context.Context, id int64, groupID int, status string) error {
	switch status {
	case "active", "banned", "deleted":
	default:
		return fmt.Errorf("service: 非法用户状态 %q", status)
	}
	if id <= 0 {
		return fmt.Errorf("service: 非法用户 id")
	}
	if err := s.repo.AdminUpdateUser(ctx, id, groupID, status); err != nil {
		return fmt.Errorf("service: 更新用户失败: %w", err)
	}
	return nil
}

// Overview 返回总览统计。
func (s *AdminManageService) Overview(ctx context.Context) (mysql.AdminOverviewRow, error) {
	row, err := s.repo.AdminOverview(ctx)
	if err != nil {
		return mysql.AdminOverviewRow{}, fmt.Errorf("service: 总览统计失败: %w", err)
	}
	return row, nil
}

// UserDetail 用户详情（含积分流水/订单/设备）。
func (s *AdminManageService) UserDetail(ctx context.Context, id int64) (mysql.UserDetail, error) {
	if id <= 0 {
		return mysql.UserDetail{}, fmt.Errorf("service: 非法用户 id")
	}
	d, err := s.repo.AdminUserDetail(ctx, id)
	if err != nil {
		return mysql.UserDetail{}, fmt.Errorf("service: 用户详情失败: %w", err)
	}
	return d, nil
}

// VodDetail 片库详情。
func (s *AdminManageService) VodDetail(ctx context.Context, id int) (mysql.VodDetail, error) {
	if id <= 0 {
		return mysql.VodDetail{}, fmt.Errorf("service: 非法影片 id")
	}
	v, err := s.repo.AdminVodDetail(ctx, id)
	if err != nil {
		return mysql.VodDetail{}, fmt.Errorf("service: 片库详情失败: %w", err)
	}
	return v, nil
}

// UpdateVod 改分类与状态。
func (s *AdminManageService) UpdateVod(ctx context.Context, id, categoryID int, status string) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法影片 id")
	}
	if err := validateStatus(status); err != nil {
		return err
	}
	if err := s.repo.AdminUpdateVod(ctx, id, categoryID, status); err != nil {
		return fmt.Errorf("service: 更新影片失败: %w", err)
	}
	return nil
}

// Trend 返回最近 N 天入库趋势。
func (s *AdminManageService) Trend(ctx context.Context, days int) ([]mysql.TrendPoint, error) {
	out, err := s.repo.AdminTrend(ctx, days)
	if err != nil {
		return nil, fmt.Errorf("service: 入库趋势失败: %w", err)
	}
	return out, nil
}

// OrdersTrend 返回最近 N 天已支付订单趋势（概览面积图用）。
func (s *AdminManageService) OrdersTrend(ctx context.Context, days int) ([]mysql.OrderTrendPoint, error) {
	out, err := s.repo.AdminOrderTrend(ctx, days)
	if err != nil {
		return nil, fmt.Errorf("service: 订单趋势失败: %w", err)
	}
	return out, nil
}
