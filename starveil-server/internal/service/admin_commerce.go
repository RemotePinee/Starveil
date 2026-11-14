package service

import (
	"context"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// AdminCommerceRepo 是交易类后台读写契约。
type AdminCommerceRepo interface {
	AdminListCards(ctx context.Context, status string, limit int) ([]mysql.CardRow, error)
	AdminGenerateCards(ctx context.Context, count int, kind string, money float64, points, days int) (int, error)
	AdminSetCardStatus(ctx context.Context, id int64, sale int) error
	AdminDeleteCard(ctx context.Context, id int64) error

	AdminListPayChannels(ctx context.Context) ([]mysql.PayChannelRow, error)
	AdminSavePayChannel(ctx context.Context, p mysql.PayChannelRow) (int, error)
	AdminDeletePayChannel(ctx context.Context, id int) error
}

// AdminCommerceService 承载交易类校验。
type AdminCommerceService struct {
	repo AdminCommerceRepo
}

// NewAdminCommerceService 构造服务。
func NewAdminCommerceService(repo AdminCommerceRepo) *AdminCommerceService {
	return &AdminCommerceService{repo: repo}
}

// Cards 返回卡密列表。
func (s *AdminCommerceService) Cards(ctx context.Context, status string, limit int) ([]mysql.CardRow, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	out, err := s.repo.AdminListCards(ctx, status, limit)
	if err != nil {
		return nil, fmt.Errorf("service: 卡密列表失败: %w", err)
	}
	return out, nil
}

// GenerateCards 批量生成卡密。
func (s *AdminCommerceService) GenerateCards(ctx context.Context, count int, kind string, money float64, points, days int) (int, error) {
	switch kind {
	case "vip", "points", "money":
	default:
		return 0, fmt.Errorf("service: 非法卡密类型 %q", kind)
	}
	if count <= 0 || count > 500 {
		return 0, fmt.Errorf("service: 生成数量需在 1-500")
	}
	made, err := s.repo.AdminGenerateCards(ctx, count, kind, money, points, days)
	if err != nil {
		return 0, fmt.Errorf("service: 生成卡密失败: %w", err)
	}
	return made, nil
}

// SetCardStatus 停用/启用卡密。
func (s *AdminCommerceService) SetCardStatus(ctx context.Context, id int64, sale int) error {
	if id <= 0 || (sale != 0 && sale != 1) {
		return fmt.Errorf("service: 非法卡密参数")
	}
	return s.repo.AdminSetCardStatus(ctx, id, sale)
}

// DeleteCard 删除未使用卡密。
func (s *AdminCommerceService) DeleteCard(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法卡密 id")
	}
	return s.repo.AdminDeleteCard(ctx, id)
}

// PayChannels 返回支付渠道。
func (s *AdminCommerceService) PayChannels(ctx context.Context) ([]mysql.PayChannelRow, error) {
	out, err := s.repo.AdminListPayChannels(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 支付渠道列表失败: %w", err)
	}
	return out, nil
}

// SavePayChannel 保存支付渠道。
func (s *AdminCommerceService) SavePayChannel(ctx context.Context, p mysql.PayChannelRow) (int, error) {
	if err := validateStatus(p.Status); err != nil {
		return 0, err
	}
	id, err := s.repo.AdminSavePayChannel(ctx, p)
	if err != nil {
		return 0, fmt.Errorf("service: 保存支付渠道失败: %w", err)
	}
	return id, nil
}

// DeletePayChannel 删除支付渠道。
func (s *AdminCommerceService) DeletePayChannel(ctx context.Context, id int) error {
	if id <= 0 {
		return fmt.Errorf("service: 非法渠道 id")
	}
	return s.repo.AdminDeletePayChannel(ctx, id)
}
