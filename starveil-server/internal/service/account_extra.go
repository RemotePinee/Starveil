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

// TaskItem 是任务中心一条记录（对齐 mac_task + task_log）。
type TaskItem struct {
	TaskID    int    `json:"task_id"`
	Name      string `json:"task_name"`
	Desc      string `json:"task_desc"`
	Icon      string `json:"task_icon"`
	Points    int    `json:"task_points"`
	Target    int    `json:"task_target"`
	Progress  int    `json:"progress"`
	Claimable bool   `json:"claimable"`
	Claimed   bool   `json:"claimed"`
}

// Tasks 返回任务中心状态：定义来自 task 表，进度来自 task_log。
//
// 进度来源按 action 分流：签到看当天是否已签，观看看当日秒数，分享看当天是否已发。
func (s *AccountService) Tasks(ctx context.Context, id int64) ([]TaskItem, float64, error) {
	now := s.now()
	day := now.Format("2006-01-02")
	defs, err := s.repo.ListTasks(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 任务列表失败: %w", err)
	}
	signed, err := s.repo.SignedToday(ctx, id, now)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 查询签到状态失败: %w", err)
	}
	seconds, err := s.repo.TodayViewSeconds(ctx, id, now)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 查询观看时长失败: %w", err)
	}
	shared, err := s.repo.AwardedToday(ctx, id, "share", day)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 查询分享状态失败: %w", err)
	}
	progress, err := s.repo.TaskProgressToday(ctx, id, day)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 查询任务进度失败: %w", err)
	}
	profile, err := s.repo.Profile(ctx, id, now)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 读取账号失败: %w", err)
	}

	out := buildTaskItems(defs, progress, signed, seconds, shared)
	for _, item := range out {
		// 把最新进度落库，后台能看到"进行到哪一步"
		if item.Progress > 0 {
			_ = s.repo.SetTaskProgress(ctx, id, item.TaskID, taskActionOf(defs, item.TaskID), item.Progress, day)
		}
	}
	return out, profile.Points, nil
}

// buildTaskItems 合并任务定义与当天进度。
func buildTaskItems(
	defs []mysql.TaskDef, progress map[int]mysql.TaskProgress, signed bool, seconds int, shared bool,
) []TaskItem {
	out := make([]TaskItem, 0, len(defs))
	for _, d := range defs {
		item := TaskItem{TaskID: d.ID, Name: d.Name, Desc: d.Desc, Icon: d.Icon, Points: d.Points, Target: d.Target}
		item.Progress = taskProgress(d.Action, d.Target, signed, seconds, shared)
		if p, ok := progress[d.ID]; ok {
			if p.Progress > item.Progress {
				item.Progress = p.Progress
			}
			item.Claimed = p.Claimed
		}
		item.Claimable = !item.Claimed && item.Progress >= d.Target && d.Target > 0
		out = append(out, item)
	}
	return out
}

// taskActionOf 反查任务动作（用于写进度）。
func taskActionOf(defs []mysql.TaskDef, taskID int) string {
	for _, d := range defs {
		if d.ID == taskID {
			return d.Action
		}
	}
	return ""
}

// taskProgress 按任务动作算出当前进度。
func taskProgress(action string, target int, signed bool, seconds int, shared bool) int {
	switch action {
	case "sign":
		if signed {
			return target
		}
	case "watch":
		return seconds
	case "share":
		if shared {
			return target
		}
	}
	return 0
}

// ClaimTask 领取任务奖励。
func (s *AccountService) ClaimTask(ctx context.Context, id int64, taskID int) (int, float64, error) {
	day := s.now().Format("2006-01-02")
	items, _, err := s.Tasks(ctx, id)
	if err != nil {
		return 0, 0, err
	}
	var target TaskItem
	for _, t := range items {
		if t.TaskID == taskID {
			target = t
			break
		}
	}
	if target.TaskID == 0 {
		return 0, 0, ErrWeakInput
	}
	applied, balance, err := s.repo.ClaimTask(ctx, id, taskID, target.Points, day)
	if err != nil {
		return 0, 0, fmt.Errorf("service: 领取任务奖励失败: %w", err)
	}
	if !applied {
		profile, perr := s.repo.Profile(ctx, id, s.now())
		if perr != nil {
			return 0, 0, fmt.Errorf("service: 读取积分失败: %w", perr)
		}
		return 0, profile.Points, nil
	}
	return target.Points, balance, nil
}

// ShareScore 分享奖励：每天首次有效，同时记入任务进度。
func (s *AccountService) ShareScore(ctx context.Context, id int64) (float64, bool, float64, error) {
	points := settingOr(ctx, s, "share_points")
	if points <= 0 {
		return 0, false, 0, nil
	}
	day := s.now().Format("2006-01-02")
	balance, applied, err := s.repo.AwardOnce(ctx, id, float64(points), "share", day)
	if err != nil {
		return 0, false, 0, fmt.Errorf("service: 发放分享奖励失败: %w", err)
	}
	if applied {
		s.syncTaskProgress(ctx, id, "share", 1, day)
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

// WatchClaim 观看奖励：按当日累计秒数折算，一天只发一次。
func (s *AccountService) WatchClaim(ctx context.Context, id int64) (int, bool, float64, error) {
	now := s.now()
	day := now.Format("2006-01-02")
	step := settingOr(ctx, s, "view_seconds_award_step")
	if step <= 0 {
		return 0, false, 0, nil
	}
	/*
	 * 每档给多少积分取自「基础 → 观看奖励积分」（watch_points），默认 1。
	 * 界面标签是「观看 30 分钟奖励」，语义是「每满一个步长给多少分」。
	 * 填 0 = 不发奖励（与「付费墙关掉 = 全部免费」同一套约定），
	 * 所以这里不能用"没配就补 1"的兜底——那会让运营填 0 之后仍然发分。
	 */
	perStep := settingOr(ctx, s, "watch_points")
	if perStep <= 0 {
		return 0, false, 0, nil
	}
	seconds, err := s.repo.TodayViewSeconds(ctx, id, now)
	if err != nil {
		return 0, false, 0, fmt.Errorf("service: 查询观看时长失败: %w", err)
	}
	points := (seconds / step) * perStep
	if points <= 0 {
		return seconds, false, 0, nil
	}
	balance, applied, err := s.repo.AwardOnce(ctx, id, float64(points), "watch", day)
	if err != nil {
		return seconds, false, 0, fmt.Errorf("service: 发放观看奖励失败: %w", err)
	}
	if applied {
		s.syncTaskProgress(ctx, id, "watch", seconds, day)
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

// syncTaskProgress 把动作进度同步到 task_log（找不到对应任务就静默跳过）。
func (s *AccountService) syncTaskProgress(ctx context.Context, id int64, action string, progress int, day string) {
	defs, err := s.repo.ListTasks(ctx)
	if err != nil {
		return
	}
	for _, d := range defs {
		if d.Action == action {
			_ = s.repo.SetTaskProgress(ctx, id, d.ID, action, progress, day)
			return
		}
	}
}

// Groups 返回可升级的会员组。
func (s *AccountService) Groups(ctx context.Context) ([]mysql.GroupRow, error) {
	list, err := s.repo.ListGroups(ctx)
	if err != nil {
		return nil, fmt.Errorf("service: 会员组列表失败: %w", err)
	}
	return list, nil
}

// Totals 返回资料页聚合：金币余额与累计观看秒数。
//
// 数据来源见仓库的 AccountRepo.Totals：金币读 account.gold（当前无发放路径，
// 恒 0 是预期），观看时长是 view_seconds_daily 的 SUM。
func (s *AccountService) Totals(ctx context.Context, id int64) (mysql.AccountTotals, error) {
	t, err := s.repo.Totals(ctx, id)
	if err != nil {
		return mysql.AccountTotals{}, fmt.Errorf("service: 读取账号聚合失败: %w", err)
	}
	return t, nil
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
