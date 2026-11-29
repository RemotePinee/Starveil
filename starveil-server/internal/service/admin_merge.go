package service

import (
	"context"
	"fmt"
	"strings"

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

// MergeSplit 按 merge_id 拆分一对合并：结构还原 + 归档个人数据插回源作品。
//
// 存活行（合并后新建/保留的收藏、进度等）留在目标，这是方案已定口径；
// 4417 只拦「目标后来又被合并」的链式拆分。
func (s *AdminCollectService) MergeSplit(ctx context.Context, mergeID int64, operator string) (int, error) {
	if mergeID <= 0 {
		return 0, ErrWeakInput
	}
	id, err := s.repo.MergeSplit(ctx, mergeID, operator)
	if err != nil {
		return 0, fmt.Errorf("service: 拆分失败: %w", err)
	}
	return id, nil
}

// MergeCandidateList 是候选分页结果。
type MergeCandidateList struct {
	List  []mysql.MergeCandidateRow `json:"list"`
	Total int                       `json:"total"`
	Page  int                       `json:"page"`
	Limit int                       `json:"limit"`
}

// MergeCandidates 列出归并候选；kind=cross|same，status 为空表示全部。
func (s *AdminCollectService) MergeCandidates(ctx context.Context, kind, status string, page, limit int) (MergeCandidateList, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}
	list, total, err := s.repo.ListMergeCandidates(ctx, kind, status, limit, (page-1)*limit)
	if err != nil {
		return MergeCandidateList{}, fmt.Errorf("service: 候选列表失败: %w", err)
	}
	return MergeCandidateList{List: list, Total: total, Page: page, Limit: limit}, nil
}

// RejectMergeCandidate 把待处理候选驳回；理由必填，供后续复核与追责。
func (s *AdminCollectService) RejectMergeCandidate(ctx context.Context, id int64, reason, operator string) error {
	reason = strings.TrimSpace(reason)
	if id <= 0 || reason == "" || len(reason) > 255 {
		return ErrWeakInput
	}
	if err := s.repo.RejectMergeCandidate(ctx, id, reason, operator); err != nil {
		return fmt.Errorf("service: 驳回候选失败: %w", err)
	}
	return nil
}

// RenumberVod 把 legacy_sparse 作品的 sid 压密：结构/续播/弹幕同一事务，成功后清标记。
func (s *AdminCollectService) RenumberVod(ctx context.Context, vodID int) (mysql.RenumberResult, error) {
	if vodID <= 0 {
		return mysql.RenumberResult{}, ErrWeakInput
	}
	res, err := s.repo.RenumberVod(ctx, vodID)
	if err != nil {
		return mysql.RenumberResult{}, fmt.Errorf("service: 重排线路失败: %w", err)
	}
	return res, nil
}

// MergeAuditList 是合并审计分页结果。
type MergeAuditList struct {
	List  []mysql.MergeAuditRow `json:"list"`
	Total int                   `json:"total"`
	Page  int                   `json:"page"`
	Limit int                   `json:"limit"`
}

// MergeAudits 列出合并记录（时间倒序）；默认最近 100 条，最多 500。
func (s *AdminCollectService) MergeAudits(ctx context.Context, page, limit int) (MergeAuditList, error) {
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 500 {
		limit = 100
	}
	list, total, err := s.repo.ListMergeAudits(ctx, limit, (page-1)*limit)
	if err != nil {
		return MergeAuditList{}, fmt.Errorf("service: 合并审计查询失败: %w", err)
	}
	return MergeAuditList{List: list, Total: total, Page: page, Limit: limit}, nil
}
