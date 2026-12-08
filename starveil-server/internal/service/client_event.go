package service

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// 允许落库的客户端事件；新增事件必须在这里显式加白。
func clientEventAllowed(event string) bool {
	return event == "vod_card_click"
}

// validEventPosition 只接受 assistant:<1-4 位数字>。
func validEventPosition(s string) bool {
	const prefix = "assistant:"
	if !strings.HasPrefix(s, prefix) {
		return false
	}
	num := s[len(prefix):]
	if len(num) == 0 || len(num) > 4 {
		return false
	}
	for _, r := range num {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// ReportClientEvent 校验并落一条埋点。
//
// 未知事件按 204 丢弃（避免探测白名单）；不存 IP / 账号等 PII；
// position 只接受 `assistant:<1-4位序号>`；平台只认 web/android/ios（iOS 与 Android 同为原生端）。
func (s *AccountService) ReportClientEvent(ctx context.Context, accountID int64, ip, event, target, position, platform string, vodID int) error {
	event = strings.TrimSpace(event)
	if !clientEventAllowed(event) {
		return nil
	}
	target = strings.ToLower(strings.TrimSpace(target))
	if target != "detail" && target != "play" {
		return ErrWeakInput
	}
	platform = strings.ToLower(strings.TrimSpace(platform))
	if platform != "" && platform != "web" && platform != "android" && platform != "ios" {
		return ErrWeakInput
	}
	position = strings.TrimSpace(position)
	if !validEventPosition(position) || vodID <= 0 {
		return ErrWeakInput
	}
	// 限频器不可用（未配 Redis / 连接失败 / 脚本错误）时直接丢弃事件：
	// 埋点是 fire-and-forget，但绝不能因为限频故障变成无限写库。
	if s.eventGuard == nil {
		return nil
	}
	key := "assistant:event:acct:" + strconv.FormatInt(accountID, 10)
	if accountID <= 0 {
		key = "assistant:event:ip:" + ip
	}
	allowed, wait, err := s.eventGuard.Allow(ctx, key, 1, time.Second)
	if err != nil || !allowed {
		_ = wait
		return nil
	}
	if err := s.repo.InsertClientEvent(ctx, event, vodID, target, position, platform); err != nil {
		return fmt.Errorf("service: 记录埋点失败: %w", err)
	}
	return nil
}
