package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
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

// ErrMergeConflicts 表示计划里仍有冲突，未执行任何写入。
var ErrMergeConflicts = errors.New("mysql: 合并计划存在冲突")

// ErrMergeStateChanged 表示 dry_run 之后数据漂移，apply 拒绝。
var ErrMergeStateChanged = errors.New("mysql: 合并计划已过期")

// ErrMergeBusy 表示命名锁等待超时。
var ErrMergeBusy = errors.New("mysql: 合并锁被占用")

func (r *AdminOpsRepo) MergeApply(ctx context.Context, targetID int, mergedIDs []int, fingerprint, requestID, operator string) (MergeResult, error) {
	ids, err := normalizeMergeIDs(targetID, mergedIDs)
	if err != nil {
		return MergeResult{}, err
	}
	release, err := r.lockMerge(ctx, targetID, ids)
	if err != nil {
		return MergeResult{}, err
	}
	defer release()

	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return MergeResult{}, fmt.Errorf("mysql: 开启合并事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// 锁住双方作品行：后续 preflight 读到的就是冻结快照。
	if err := lockVodRows(ctx, tx, append([]int{targetID}, ids...)); err != nil {
		return MergeResult{}, err
	}
	plan, err := r.MergePreflight(ctx, targetID, ids)
	if err != nil {
		return MergeResult{}, err
	}
	if plan.Fingerprint != fingerprint {
		return MergeResult{Plan: plan}, ErrMergeStateChanged
	}
	if len(plan.Blockers) > 0 {
		return MergeResult{Plan: plan}, ErrMergeConflicts
	}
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
	keys := make([]string, 0, len(ids)+2)
	keys = append(keys, "merge:batch", "vod:"+strconv.Itoa(targetID))
	for _, id := range ids {
		keys = append(keys, "vod:"+strconv.Itoa(id))
	}
	sort.Strings(keys[2:]) // target 固定在 batch 之后；其余升序，避免成环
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
	mergeID, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取合并日志 id 失败: %w", err)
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
	return mergeID, nil
}

// moveLines 按 sid_map 搬线路与剧集；新 sid 都大于目标现有 sid，不会撞 uk_ep。
func moveLines(ctx context.Context, tx *sql.Tx, target int, mp MergedPlan) error {
	sids := make([]int, 0, len(mp.SidMap))
	for old := range mp.SidMap {
		sids = append(sids, old)
	}
	sort.Ints(sids)
	for _, oldSid := range sids {
		newSid := mp.SidMap[oldSid]
		if _, err := tx.ExecContext(ctx,
			"UPDATE vod_line SET vod_id = ?, sid = ? WHERE vod_id = ? AND sid = ?",
			target, newSid, mp.VodID, oldSid); err != nil {
			return fmt.Errorf("mysql: 迁移线路失败: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE vod_episode SET vod_id = ?, source_index = ? WHERE vod_id = ? AND source_index = ?",
			target, newSid, mp.VodID, oldSid); err != nil {
			return fmt.Errorf("mysql: 迁移剧集失败: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx,
		"UPDATE vod_source SET vod_id = ?, priority = GREATEST(priority, 100) WHERE vod_id = ?",
		target, mp.VodID); err != nil {
		return fmt.Errorf("mysql: 迁移源绑定失败: %w", err)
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
