package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// MergeApply 在锁与事务内执行合并：先重算指纹，再搬线路/引用、写日志、软删源作品。
//
// 调用前必须满足队列闸门（暂停 + 在途为 0）；本函数自己负责 MySQL 命名锁与事务。
// 任何一步失败整段回滚，不留半合并状态。
type MergeResult struct {
	TargetVodID  int       `json:"target_vod_id"`
	MergedVodIDs []int     `json:"merged_vod_ids"`
	MergeIDs     []int64   `json:"merge_ids"`
	Plan         MergePlan `json:"plan"`
}

// MergeBlockerError 携带硬阻断的机器码，handler 据此映射 4416/4418/409。
// 软冲突（会被去重/覆盖的行）不在这里，放在计划里展示。
type MergeBlockerError struct {
	Codes []string
}

func (e *MergeBlockerError) Error() string {
	return "mysql: 合并计划存在硬阻断: " + strings.Join(e.Codes, ",")
}

// ErrMergeStateChanged 表示 dry_run 之后数据漂移，apply 拒绝。
var ErrMergeStateChanged = errors.New("mysql: 合并计划已过期")

// ErrMergeBusy 表示命名锁等待超时。
var ErrMergeBusy = errors.New("mysql: 合并锁被占用")

func (r *AdminOpsRepo) MergeApply(ctx context.Context, targetID int, mergedIDs []int, fingerprint, requestID, operator string) (MergeResult, error) {
	ids, err := normalizeMergeIDs(targetID, mergedIDs)
	if err != nil {
		return MergeResult{}, err
	}
	if res, done, err := r.idempotentResult(ctx, targetID, requestID, ids); err != nil {
		return MergeResult{}, err
	} else if done {
		return res, nil
	}
	release, tx, plan, err := r.prepareApply(ctx, targetID, ids, fingerprint)
	if err != nil {
		var partial MergeResult
		if plan.TargetVodID != 0 {
			partial.Plan = plan
		}
		return partial, err
	}
	defer release()
	res := MergeResult{TargetVodID: targetID, MergedVodIDs: ids, Plan: plan}
	for _, mp := range plan.Merged {
		mergeID, err := r.applyOne(ctx, tx, targetID, mp, requestID, operator)
		if err != nil {
			return MergeResult{}, err
		}
		res.MergeIDs = append(res.MergeIDs, mergeID)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE vod SET updated_at = NOW(3) WHERE id = ?", targetID); err != nil {
		return MergeResult{}, fmt.Errorf("mysql: 更新目标更新时间失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return MergeResult{}, fmt.Errorf("mysql: 提交合并失败: %w", err)
	}
	return res, nil
}

// lockMerge 拿 merge:batch 与按 id 升序的 vod:<id> 命名锁（同一连接，defer 释放）。
func (r *AdminOpsRepo) lockMerge(ctx context.Context, targetID int, ids []int) (func(), error) {
	conn, err := r.db.db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("mysql: 获取合并锁连接失败: %w", err)
	}
	all := append([]int{targetID}, ids...)
	sort.Ints(all) // target 也进升序：target=10/merged=5 与 target=5/merged=10 才不会反序
	keys := make([]string, 0, len(all)+1)
	keys = append(keys, "merge:batch")
	for _, id := range all {
		keys = append(keys, "vod:"+strconv.Itoa(id))
	}
	held := make([]string, 0, len(keys))
	releaseAll := func() {
		for i := len(held) - 1; i >= 0; i-- {
			var got sql.NullInt64
			_ = conn.QueryRowContext(context.WithoutCancel(ctx), "SELECT RELEASE_LOCK(?)", held[i]).Scan(&got)
		}
		_ = conn.Close()
	}
	for _, key := range keys {
		var got sql.NullInt64
		if err := conn.QueryRowContext(ctx, "SELECT GET_LOCK(?, 5)", key).Scan(&got); err != nil {
			releaseAll()
			return nil, fmt.Errorf("mysql: 获取合并锁失败: %w", err)
		}
		if !got.Valid || got.Int64 != 1 {
			releaseAll()
			return nil, fmt.Errorf("%w: %s", ErrMergeBusy, key)
		}
		held = append(held, key)
	}
	return releaseAll, nil
}

// lockVodRows 锁住参与合并的 vod 行。
func lockVodRows(ctx context.Context, tx *sql.Tx, ids []int) error {
	//nolint:gosec // 占位符数量来自 ids，值全部走参数
	query := "SELECT id FROM vod WHERE id IN (" + placeholders(len(ids)) + ") ORDER BY id FOR UPDATE"
	rows, err := tx.QueryContext(ctx, query, intArgs(ids)...)
	if err != nil {
		return fmt.Errorf("mysql: 锁定作品失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return fmt.Errorf("mysql: 扫描锁定作品失败: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("mysql: 遍历锁定作品失败: %w", err)
	}
	return nil
}

// applyOne 执行单对 target/merged 的搬运，返回 merge log id。
func (r *AdminOpsRepo) applyOne(ctx context.Context, tx *sql.Tx, target int, mp MergedPlan, requestID, operator string) (int64, error) {
	mergeID, err := writeMergeLog(ctx, tx, target, mp, requestID, operator)
	if err != nil {
		return 0, err
	}
	if err := moveLines(ctx, tx, target, mp); err != nil {
		return 0, err
	}
	if err := moveRefs(ctx, tx, mergeID, target, mp.VodID); err != nil {
		return 0, err
	}
	if err := mergeSourceInto(ctx, tx, target, mp.VodID); err != nil {
		return 0, err
	}
	if err := markCandidateMerged(ctx, tx, target, mp.VodID, operator); err != nil {
		return 0, err
	}
	return mergeID, nil
}

// writeMergeLog 写一对 target/merged 的合并日志，返回 merge_id。
func writeMergeLog(ctx context.Context, tx *sql.Tx, target int, mp MergedPlan, requestID, operator string) (int64, error) {
	sidMap, err := json.Marshal(mp.SidMap)
	if err != nil {
		return 0, fmt.Errorf("mysql: 编码 sid_map 失败: %w", err)
	}
	refs, err := json.Marshal(mp.Refs)
	if err != nil {
		return 0, fmt.Errorf("mysql: 编码 refs_moved 失败: %w", err)
	}
	var hitsBefore, hitsAfter int
	if err := tx.QueryRowContext(ctx, "SELECT hits FROM vod WHERE id = ?", target).Scan(&hitsBefore); err != nil {
		return 0, fmt.Errorf("mysql: 读取目标热度失败: %w", err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT hits FROM vod WHERE id = ?", mp.VodID).Scan(&hitsAfter); err != nil {
		return 0, fmt.Errorf("mysql: 读取被并热度失败: %w", err)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO vod_merge_log
 (request_id, target_vod_id, merged_vod_id, sid_map, refs_moved, hits_before, hits_after, operator)
 VALUES (?,?,?,?,?,?,?,?)`, requestID, target, mp.VodID, sidMap, refs, hitsBefore, hitsBefore+hitsAfter, operator)
	if err != nil {
		return 0, fmt.Errorf("mysql: 写合并日志失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取合并日志 id 失败: %w", err)
	}
	return id, nil
}

// moveLines 按 sid_map 搬线路与剧集；新 sid 都大于目标现有 sid，不会撞 uk_ep。
func moveLines(ctx context.Context, tx *sql.Tx, target int, mp MergedPlan) error {
	sids := make([]int, 0, len(mp.SidMap))
	for old := range mp.SidMap {
		sids = append(sids, old)
	}
	sort.Ints(sids)
	reused := make(map[int]bool, len(mp.Reused))
	for _, sid := range mp.Reused {
		reused[sid] = true
	}
	for _, oldSid := range sids {
		if err := moveOneLine(ctx, tx, target, mp.VodID, oldSid, mp.SidMap[oldSid], reused[mp.SidMap[oldSid]]); err != nil {
			return err
		}
	}
	// 映射表之外的脏弹幕行（vod_sid 不在线路里）也别留成孤儿：跟着 vod 走、sid 原样保留。
	if _, err := tx.ExecContext(ctx,
		"UPDATE danmaku SET vod_id = ? WHERE vod_id = ?", target, mp.VodID); err != nil {
		return fmt.Errorf("mysql: 迁移弹幕失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE vod_source SET vod_id = ?, priority = GREATEST(priority, 100) WHERE vod_id = ?",
		target, mp.VodID); err != nil {
		return fmt.Errorf("mysql: 迁移源绑定失败: %w", err)
	}
	return nil
}

// moveOneLine 搬一条线路：复用墓碑就接管 sid、删源线；否则整行改 sid。
func moveOneLine(ctx context.Context, tx *sql.Tx, target, source, oldSid, newSid int, reused bool) error {
	var err error
	if reused {
		err = takeOverLine(ctx, tx, target, source, oldSid, newSid)
	} else {
		err = migrateLine(ctx, tx, target, source, oldSid, newSid)
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE vod_episode SET vod_id = ?, source_index = ? WHERE vod_id = ? AND source_index = ?",
		target, newSid, source, oldSid); err != nil {
		return fmt.Errorf("mysql: 迁移剧集失败: %w", err)
	}
	// 弹幕按线路号分开存：只改 vod_id 会把所有 sid 堆到 0，按集取数就串了。
	if _, err := tx.ExecContext(ctx,
		"UPDATE danmaku SET vod_id = ?, vod_sid = ? WHERE vod_id = ? AND vod_sid = ?",
		target, newSid, source, oldSid); err != nil {
		return fmt.Errorf("mysql: 迁移弹幕失败: %w", err)
	}
	return nil
}

// mergeSourceInto 合并热度并软删源作品，同时释放它的源键（uk_source 允许多 NULL）。
func mergeSourceInto(ctx context.Context, tx *sql.Tx, target, source int) error {
	if _, err := tx.ExecContext(ctx, `UPDATE vod v JOIN vod s ON s.id = ?
 SET v.hits = v.hits + s.hits WHERE v.id = ?`, source, target); err != nil {
		return fmt.Errorf("mysql: 合并热度失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE vod SET deleted_at = NOW(3), merged_into = ?,
 source_site_id = 0, source_vod_id = NULL WHERE id = ?`, target, source); err != nil {
		return fmt.Errorf("mysql: 软删被并作品失败: %w", err)
	}
	return nil
}

// existingMerges 按 request_id 找已落地的合并（幂等重试）。
func (r *AdminOpsRepo) existingMerges(ctx context.Context, targetID int, requestID string, ids []int) ([]int64, error) {
	args := make([]any, 0, len(ids)+1)
	args = append(args, requestID)
	for _, id := range ids {
		args = append(args, id)
	}
	//nolint:gosec // 拼接的只有本函数生成的占位符，值全部走参数
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, target_vod_id FROM vod_merge_log
 WHERE request_id = ? AND split_at IS NULL AND merged_vod_id IN (`+placeholders(len(ids))+`)`, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 读取合并幂等记录失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []int64
	for rows.Next() {
		var (
			id     int64
			target int
		)
		if err := rows.Scan(&id, &target); err != nil {
			return nil, fmt.Errorf("mysql: 扫描合并幂等记录失败: %w", err)
		}
		if target != targetID {
			return nil, ErrMergeStateChanged
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// markCandidateMerged 把这对作品的候选标记为已合并，避免一直挂在待处理队列。
func markCandidateMerged(ctx context.Context, tx *sql.Tx, target, merged int, operator string) error {
	a, b := target, merged
	if a > b {
		a, b = b, a
	}
	if _, err := tx.ExecContext(ctx, `UPDATE vod_merge_candidate
 SET status = 'manual_merged', decided_by = ?, decided_at = NOW(3), reason = 'merge apply'
 WHERE kind = 'cross' AND vod_a_id = ? AND vod_b_id = ?`, operator, a, b); err != nil {
		return fmt.Errorf("mysql: 标记候选已合并失败: %w", err)
	}
	return nil
}

// idempotentResult 处理同一 request_id 的重试：全中直接成功返回，半中视为状态异常。
func (r *AdminOpsRepo) idempotentResult(ctx context.Context, targetID int, requestID string, ids []int) (MergeResult, bool, error) {
	existing, err := r.existingMerges(ctx, targetID, requestID, ids)
	if err != nil {
		return MergeResult{}, false, err
	}
	if len(existing) == 0 {
		return MergeResult{}, false, nil
	}
	res := MergeResult{TargetVodID: targetID, MergedVodIDs: ids, MergeIDs: existing}
	if len(existing) == len(ids) {
		return res, true, nil
	}
	return res, false, ErrMergeStateChanged
}

// blockerError 把计划里的硬阻断转换成带 code 的错误。
func blockerError(plan MergePlan) error {
	codes := make([]string, 0, len(plan.Blockers))
	for _, b := range plan.Blockers {
		codes = append(codes, b.Code)
	}
	return &MergeBlockerError{Codes: codes}
}

// prepareApply 取锁、开事务、锁作品行并重算指纹/阻断。
func (r *AdminOpsRepo) prepareApply(ctx context.Context, targetID int, ids []int, fingerprint string) (func(), *sql.Tx, MergePlan, error) {
	release, err := r.lockMerge(ctx, targetID, ids)
	if err != nil {
		return nil, nil, MergePlan{}, err
	}
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		release()
		return nil, nil, MergePlan{}, fmt.Errorf("mysql: 开启合并事务失败: %w", err)
	}
	if err := lockVodRows(ctx, tx, append([]int{targetID}, ids...)); err != nil {
		release()
		_ = tx.Rollback()
		return nil, nil, MergePlan{}, err
	}
	plan, err := r.MergePreflight(ctx, targetID, ids)
	if err != nil {
		release()
		_ = tx.Rollback()
		return nil, nil, MergePlan{}, err
	}
	if plan.Fingerprint != fingerprint {
		release()
		_ = tx.Rollback()
		return nil, nil, plan, ErrMergeStateChanged
	}
	if len(plan.Blockers) > 0 {
		release()
		_ = tx.Rollback()
		return nil, nil, plan, blockerError(plan)
	}
	return release, tx, plan, nil
}

// takeOverLine 复用目标上的 retired 墓碑：置 ready 并删源线。
func takeOverLine(ctx context.Context, tx *sql.Tx, target, source, oldSid, newSid int) error {
	if _, err := tx.ExecContext(ctx,
		"UPDATE vod_line SET status = 'ready' WHERE vod_id = ? AND sid = ?", target, newSid); err != nil {
		return fmt.Errorf("mysql: 复用退役线路失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx,
		"DELETE FROM vod_line WHERE vod_id = ? AND sid = ?", source, oldSid); err != nil {
		return fmt.Errorf("mysql: 清理源线路失败: %w", err)
	}
	return nil
}

// migrateLine 把源线路整行改到目标 sid。
func migrateLine(ctx context.Context, tx *sql.Tx, target, source, oldSid, newSid int) error {
	if _, err := tx.ExecContext(ctx,
		"UPDATE vod_line SET vod_id = ?, sid = ? WHERE vod_id = ? AND sid = ?",
		target, newSid, source, oldSid); err != nil {
		return fmt.Errorf("mysql: 迁移线路失败: %w", err)
	}
	return nil
}
