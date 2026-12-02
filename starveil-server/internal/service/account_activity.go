package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// 每日观看奖励的封顶：客户端上报秒数不可信，服务端按自然日最多计入 24 小时。
const maxViewSecondsPerDay = 24 * 3600

// Favorites 返回收藏分页。
func (s *AccountService) Favorites(ctx context.Context, id int64, page, limit int) ([]mysql.FavoriteItem, int, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 60 {
		limit = 20
	}
	items, total, err := s.repo.ListFavorites(ctx, id, page, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("service: 收藏列表失败: %w", err)
	}
	return items, total, nil
}

// AddFavorite 加收藏。
func (s *AccountService) AddFavorite(ctx context.Context, id int64, vodID int) error {
	if vodID <= 0 {
		return ErrWeakInput
	}
	return s.repo.AddFavorite(ctx, id, vodID)
}

// RemoveFavorites 批量删收藏。
func (s *AccountService) RemoveFavorites(ctx context.Context, id int64, vodIDs []int) error {
	if len(vodIDs) == 0 {
		return ErrWeakInput
	}
	return s.repo.RemoveFavorites(ctx, id, vodIDs)
}

// Progress 返回单部片的进度；episodeNo>0 精确到集，<=0 返回最近一条（兼容旧客户端）。
func (s *AccountService) Progress(ctx context.Context, id int64, vodID, episodeNo int) (mysql.Progress, error) {
	if vodID <= 0 {
		return mysql.Progress{}, ErrWeakInput
	}
	return s.repo.GetProgress(ctx, id, vodID, episodeNo)
}

// SaveProgress 保存进度。
func (s *AccountService) SaveProgress(ctx context.Context, id int64, p mysql.Progress) error {
	if p.VodID <= 0 || p.Position < 0 {
		return ErrWeakInput
	}
	return s.repo.SaveProgress(ctx, id, p)
}

// ProgressList 返回最近观看。
func (s *AccountService) ProgressList(ctx context.Context, id int64, limit int) ([]mysql.Progress, error) {
	if limit <= 0 || limit > 30 {
		limit = 10
	}
	return s.repo.ListProgress(ctx, id, limit)
}

// Sign 每日签到：已签到不重复发分。
func (s *AccountService) Sign(ctx context.Context, id int64) (mysql.SignInResult, error) {
	points, err := s.repo.SettingInt(ctx, "sign_points", 0)
	if err != nil {
		return mysql.SignInResult{}, fmt.Errorf("service: 读取签到积分失败: %w", err)
	}
	return s.repo.SignIn(ctx, id, s.now(), float64(points))
}

// SignState 返回今天是否已签到、当前积分以及后台配置的签到可得积分。
func (s *AccountService) SignState(ctx context.Context, id int64) (bool, float64, int, error) {
	signed, err := s.repo.SignedToday(ctx, id, s.now())
	if err != nil {
		return false, 0, 0, fmt.Errorf("service: 查询签到状态失败: %w", err)
	}
	profile, err := s.repo.Profile(ctx, id, s.now())
	if err != nil {
		return false, 0, 0, fmt.Errorf("service: 读取积分失败: %w", err)
	}
	signPoints := settingOr(ctx, s, "sign_points")
	return signed, profile.Points, signPoints, nil
}

// ViewSeconds 累加观看时长并按步长发积分。
//
// 返回 (当日累计秒数, 本次发放积分)。步长为 0 表示不发分（默认配置）。
func (s *AccountService) ViewSeconds(ctx context.Context, id int64, seconds int) (int, float64, error) {
	if seconds <= 0 || seconds > 600 {
		// 单次上报上限 10 分钟：正常客户端每 30–60 秒报一次
		return 0, 0, ErrWeakInput
	}
	step, err := s.repo.SettingInt(ctx, "view_seconds_award_step", 0)
	if err != nil {
		return 0, 0, fmt.Errorf("service: 读取观看奖励步长失败: %w", err)
	}

	total, err := s.repo.AddViewSeconds(ctx, id, s.now(), seconds)
	if err != nil {
		return 0, 0, fmt.Errorf("service: 累加观看时长失败: %w", err)
	}
	if total > maxViewSecondsPerDay || step <= 0 {
		return minInt(total, maxViewSecondsPerDay), 0, nil
	}

	// 每跨过一个 step 发 1 分：用累计值判断，避免客户端重复上报同一段
	awarded := total/step - (total-seconds)/step
	if awarded <= 0 {
		return total, 0, nil
	}
	balance, err := s.repo.AddPoints(ctx, id, float64(awarded), "watch", "")
	if err != nil {
		return total, 0, fmt.Errorf("service: 发放观看奖励失败: %w", err)
	}
	_ = balance
	return total, float64(awarded), nil
}

// ErrNoAccount 表示账号不存在（供 handler 映射 401）。
var ErrNoAccount = errors.New("service: 账号不存在")

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
