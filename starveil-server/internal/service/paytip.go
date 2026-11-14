package service

import (
	"context"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 充值/支付提示与分享信息：字段名对齐客户端 PayDto / ShareDto。

// PayInfo 返回可用支付渠道与是否已配置商户参数。
func (s *AccountService) PayInfo(ctx context.Context) (map[string]any, error) {
	channels, err := s.repo.PayChannels(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 读取支付渠道失败: %w", err)
	}
	return map[string]any{"channels": channels, "enabled": len(channels) > 0}, nil
}

// PayTip 返回充值页提示文案与链接。
func (s *AccountService) PayTip(ctx context.Context) (map[string]any, error) {
	msg, err := s.repo.SettingString(ctx, "pay_tip_msg", "")
	if err != nil {
		return nil, fmt.Errorf("service: 读取支付提示失败: %w", err)
	}
	link, err := s.repo.SettingString(ctx, "pay_tip_url", "")
	if err != nil {
		return nil, fmt.Errorf("service: 读取支付提示链接失败: %w", err)
	}
	return map[string]any{"msg": msg, "url": link}, nil
}

// GoldTip 返回金币提现说明：兑换比例与最低提现额。
func (s *AccountService) GoldTip(ctx context.Context) (map[string]any, error) {
	perYuan := settingOr(ctx, s, "gold_per_yuan")
	minYuan := settingOr(ctx, s, "withdraw_min_yuan")
	msg, err := s.repo.SettingString(ctx, "pay_tip_msg", "")
	if err != nil {
		return nil, fmt.Errorf("service: 读取提现提示失败: %w", err)
	}
	return map[string]any{"gold_per_yuan": perYuan, "min_yuan": minYuan, "msg": msg}, nil
}

// ShareInfo 返回分享地址与邀请码。
func (s *AccountService) ShareInfo(ctx context.Context, accountID int64) (map[string]any, error) {
	base, err := s.repo.SettingString(ctx, "share_url", "")
	if err != nil {
		return nil, fmt.Errorf("service: 读取分享地址失败: %w", err)
	}
	profile, err := s.repo.Profile(ctx, accountID, s.now())
	if err != nil {
		return nil, fmt.Errorf("service: 读取账号失败: %w", err)
	}
	url := base
	if url != "" {
		url = fmt.Sprintf("%s?invite=%d", base, profile.ID)
	}
	return map[string]any{"share_url": url, "invite_code": profile.ID}, nil
}

// Groups 已经存在；buypopedom 与 group 是同义动作，复用 UpgradeGroup。
var _ = mysql.GroupRow{}
