package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 任务中心：签到 / 观看 / 分享 三种每日奖励的状态与领取。
//
// 发放原则：一天一次，靠 points_ledger 的 (reason, ref=日期) 判重，
// 不是靠内存标记，进程重启也不会重复发。

// Task 返回任务中心状态。
func (s *AccountService) Task(ctx context.Context, id int64) (mysql.TaskState, error) {
	now := s.now()
	day := now.Format("2006-01-02")

	signed, err := s.repo.SignedToday(ctx, id, now)
	if err != nil {
		return mysql.TaskState{}, fmt.Errorf("service: 查询签到状态失败: %w", err)
	}
	seconds, err := s.repo.TodayViewSeconds(ctx, id, now)
	if err != nil {
		return mysql.TaskState{}, fmt.Errorf("service: 查询观看时长失败: %w", err)
	}
	shared, err := s.repo.AwardedToday(ctx, id, "share", day)
	if err != nil {
		return mysql.TaskState{}, fmt.Errorf("service: 查询分享状态失败: %w", err)
	}
	profile, err := s.repo.Profile(ctx, id, now)
	if err != nil {
		return mysql.TaskState{}, fmt.Errorf("service: 读取账号失败: %w", err)
	}

	signPoints := float64(settingOr(ctx, s, "sign_points"))
	sharePoints := float64(settingOr(ctx, s, "share_points"))
	step := settingOr(ctx, s, "view_seconds_award_step")

	awarded := 0
	if step > 0 {
		awarded = seconds / step
	}
	return mysql.TaskState{
		SignedToday:  signed,
		SignPoints:   signPoints,
		ViewSeconds:  seconds,
		WatchAwarded: awarded,
		ShareAwarded: shared,
		SharePoints:  sharePoints,
		Points:       profile.Points,
	}, nil
}

// ShareScore 分享奖励：每天首次有效。
func (s *AccountService) ShareScore(ctx context.Context, id int64) (float64, bool, float64, error) {
	points := settingOr(ctx, s, "share_points")
	if points <= 0 {
		return 0, false, 0, nil
	}
	balance, applied, err := s.repo.AwardOnce(ctx, id, float64(points), "share", s.now().Format("2006-01-02"))
	if err != nil {
		return 0, false, 0, fmt.Errorf("service: 发放分享奖励失败: %w", err)
	}
	if !applied {
		profile, perr := s.repo.Profile(ctx, id, s.now())
		if perr != nil {
			return 0, false, 0, fmt.Errorf("service: 读取积分失败: %w", perr)
		}
		return 0, false, profile.Points, nil
	}
	return float64(points), true, balance, nil
}

// WatchClaim 观看奖励领取：按当日累计秒数折算，一天只发一次。
func (s *AccountService) WatchClaim(ctx context.Context, id int64) (int, bool, float64, error) {
	now := s.now()
	day := now.Format("2006-01-02")
	step := settingOr(ctx, s, "view_seconds_award_step")
	if step <= 0 {
		return 0, false, 0, nil
	}
	seconds, err := s.repo.TodayViewSeconds(ctx, id, now)
	if err != nil {
		return 0, false, 0, fmt.Errorf("service: 查询观看时长失败: %w", err)
	}
	points := seconds / step
	if points <= 0 {
		return seconds, false, 0, nil
	}
	balance, applied, err := s.repo.AwardOnce(ctx, id, float64(points), "watch", day)
	if err != nil {
		return seconds, false, 0, fmt.Errorf("service: 发放观看奖励失败: %w", err)
	}
	if !applied {
		profile, perr := s.repo.Profile(ctx, id, now)
		if perr != nil {
			return seconds, false, 0, fmt.Errorf("service: 读取积分失败: %w", perr)
		}
		return seconds, false, profile.Points, nil
	}
	return seconds, true, balance, nil
}

// Groups 返回可升级的会员组。
func (s *AccountService) Groups(ctx context.Context) ([]mysql.GroupRow, error) {
	list, err := s.repo.ListGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 会员组列表失败: %w", err)
	}
	return list, nil
}

// UpgradeGroup 用积分升级会员组。
func (s *AccountService) UpgradeGroup(ctx context.Context, id int64, groupID int) (float64, time.Time, error) {
	list, err := s.Groups(ctx)
	if err != nil {
		return 0, time.Time{}, err
	}
	var target mysql.GroupRow
	for _, g := range list {
		if g.ID == groupID {
			target = g
			break
		}
	}
	if target.ID == 0 {
		return 0, time.Time{}, ErrWeakInput
	}
	now := s.now()
	if err := s.repo.UpgradeGroup(ctx, id, groupID, target.Months, target.Price, now); err != nil {
		if errors.Is(err, mysql.ErrInsufficientPoints) {
			return 0, time.Time{}, ErrInsufficientPoints
		}
		return 0, time.Time{}, fmt.Errorf("service: 升级会员失败: %w", err)
	}
	return target.Price, now.AddDate(0, target.Months, 0), nil
}

// SetAvatar 更新头像地址。
func (s *AccountService) SetAvatar(ctx context.Context, id int64, url string) error {
	if url == "" || len(url) > 255 {
		return ErrWeakInput
	}
	if err := s.repo.UpdateAvatar(ctx, id, url); err != nil {
		return fmt.Errorf("service: 更新头像失败: %w", err)
	}
	return nil
}

// settingOr 读整数配置，失败按 0 处理（缺配置等于不奖励，不会误发积分）。
func settingOr(ctx context.Context, s *AccountService, key string) int {
	v, err := s.repo.SettingInt(ctx, key, 0)
	if err != nil {
		return 0
	}
	return v
}
