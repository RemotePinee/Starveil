package service

import (
	"context"
	"fmt"
	"strings"
)

// 允许落库的客户端事件；新增事件必须在这里显式加白。
func clientEventAllowed(event string) bool {
	return event == "vod_card_click"
}

// ReportClientEvent 校验并落一条埋点。
//
// 不存 IP / 账号等 PII；position 形如 `assistant:3`；平台只认 web/android。
func (s *AccountService) ReportClientEvent(ctx context.Context, accountID int64, ip, event, target, position, platform string, vodID int) error {
	event = strings.TrimSpace(event)
	if !clientEventAllowed(event) {
		return ErrWeakInput
	}
	target = strings.ToLower(strings.TrimSpace(target))
	if target != "detail" && target != "play" {
		return ErrWeakInput
	}
	platform = strings.ToLower(strings.TrimSpace(platform))
	if platform != "" && platform != "web" && platform != "android" {
		return ErrWeakInput
	}
	position = strings.TrimSpace(position)
	if len(position) > 32 {
		return ErrWeakInput
	}
	if vodID < 0 {
		return ErrWeakInput
	}
	if err := s.cool.Cool(ctx, scopeCooldownClientEvent, accountID, ip); err != nil {
		return err
	}
	if err := s.repo.InsertClientEvent(ctx, event, vodID, target, position, platform); err != nil {
		return fmt.Errorf("service: 记录埋点失败: %w", err)
	}
	return nil
}
