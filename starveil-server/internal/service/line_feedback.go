package service

import (
	"context"
	"errors"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// ReportLineFailure 记录客户端的一次播放失败。
//
// 只做计数与阈值置 broken：真正的换线路由客户端按 playUrl 的 lines 完成，
// 服务端不猜播放器错误；连续失败到阈值后，详情/播放接口自然不再优先下发这条线路。
func (s *AccountService) ReportLineFailure(ctx context.Context, accountID int64, ip string,
	vodID, sid, nid int) (mysql.EpisodeFailure, error) {
	if vodID <= 0 || sid < 0 || nid <= 0 {
		return mysql.EpisodeFailure{}, ErrWeakInput
	}
	if err := s.cool.Cool(ctx, scopeCooldownLineFeedback, accountID, ip); err != nil {
		return mysql.EpisodeFailure{}, err
	}
	out, err := s.repo.ReportLineFailure(ctx, vodID, sid, nid)
	if errors.Is(err, mysql.ErrNotFound) {
		return mysql.EpisodeFailure{}, ErrOrderNotFound
	}
	if err != nil {
		return mysql.EpisodeFailure{}, err
	}
	return out, nil
}
