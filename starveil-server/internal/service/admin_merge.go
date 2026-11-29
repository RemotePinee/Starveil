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

// MergeApply 执行合并：指纹与请求 id 必填，落地由 repo 在锁与事务内完成。
//
// 指纹不匹配返回 ErrMergeStateChanged（前端重新预检），冲突返回 ErrMergeConflicts；
// 两者都不会产生任何写入。
func (s *AdminCollectService) MergeApply(ctx context.Context, targetVodID int, mergedIDs []int,
	fingerprint, requestID, operator string) (mysql.MergeResult, error) {
	if targetVodID <= 0 || len(fingerprint) != 64 || len(requestID) == 0 || len(requestID) > 36 {
		return mysql.MergeResult{}, ErrWeakInput
	}
	res, err := s.repo.MergeApply(ctx, targetVodID, mergedIDs, fingerprint, requestID, operator)
	if err != nil {
		return res, fmt.Errorf("service: 合并执行失败: %w", err)
	}
	return res, nil
}
