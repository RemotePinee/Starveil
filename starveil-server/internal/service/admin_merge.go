package service

import (
	"context"
	"fmt"

	"github.com/RemotePinee/starveil-server/internal/repo/mysql"
)

// MergePreflight 返回只读合并计划。
//
// 这里不做锁/队列检查：预检不写数据，随时可以预览；apply 才是需要闸门的动作，
// 且必须在事务内用同一份输入重算指纹，发现 dry_run 之后有漂移就返回 state_changed。
func (s *AdminCollectService) MergePreflight(ctx context.Context, targetVodID int, mergedIDs []int) (mysql.MergePlan, error) {
	if targetVodID <= 0 {
		return mysql.MergePlan{}, ErrWeakInput
	}
	plan, err := s.repo.MergePreflight(ctx, targetVodID, mergedIDs)
	if err != nil {
		return mysql.MergePlan{}, fmt.Errorf("service: 合并预检失败: %w", err)
	}
	return plan, nil
}
