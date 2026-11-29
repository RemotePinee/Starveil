package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
)

// ErrAlreadyDense 表示该作品 sid 已经稠密且未标记 legacy_sparse，无需重排。
var ErrAlreadyDense = errors.New("mysql: 线路号已稠密")

// RenumberResult 是一次重排的结果。
type RenumberResult struct {
	VodID  int `json:"vod_id"`
	Lines  int `json:"lines"`
	Moved  int `json:"moved"`
	Before int `json:"-"`
}

// RenumberVod 把某个作品的 sid 压成 0..n-1，并同步剧集/续播/弹幕的线路号。
//
// 为什么用临时 vod_id 而不是哨兵循环：uk_ep 与 vod_line 的 PK 都带 vod_id，
// 把整部片先搬到临时 id（0）就能在不受唯一键约束的空间里随便改 sid，再搬回来。
// 临时 id 只能有一个，所以本操作与合并共用 merge:batch 锁，并要求队列已暂停
// （handler 层的闸门），不会与采集/另一个重排并发。
func (r *AdminOpsRepo) RenumberVod(ctx context.Context, vodID int) (RenumberResult, error) {
	release, err := r.lockMerge(ctx, vodID, nil)
	if err != nil {
		return RenumberResult{}, err
	}
	defer release()

	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return RenumberResult{}, fmt.Errorf("mysql: 开启重排事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := renumberTx(ctx, tx, vodID)
	if err != nil {
		return RenumberResult{}, err
	}
	if err := tx.Commit(); err != nil {
		return RenumberResult{}, fmt.Errorf("mysql: 提交重排失败: %w", err)
	}
	return res, nil
}

// renumberTx 在事务内完成读状态、迁移、重映射与恢复；提交由调用方负责。
func renumberTx(ctx context.Context, tx *sql.Tx, vodID int) (RenumberResult, error) {
	legacy, err := loadLegacyFlag(ctx, tx, vodID)
	if err != nil {
		return RenumberResult{}, err
	}
	lines, err := lineSids(ctx, tx, vodID)
	if err != nil {
		return RenumberResult{}, err
	}
	if len(lines) == 0 {
		return RenumberResult{}, fmt.Errorf("%w: 该作品没有线路", ErrWeakMergeInput)
	}
	sids := make([]int, 0, len(lines))
	for _, ln := range lines {
		sids = append(sids, ln.sid)
	}
	mapping, moved := denseMapping(sids)
	if moved == 0 {
		return finishDenseTx(ctx, tx, vodID, legacy, len(lines))
	}
	if err := moveToTemp(ctx, tx, vodID); err != nil {
		return RenumberResult{}, err
	}
	if err := remapLines(ctx, tx, vodID, lines, mapping); err != nil {
		return RenumberResult{}, err
	}
	return finishRenumberTx(ctx, tx, vodID, lines, mapping, moved)
}

// finishRenumberTx 迁回作品、恢复标签、清标记并返回结果。
func finishRenumberTx(ctx context.Context, tx *sql.Tx, vodID int, lines []lineInfo, mapping map[int]int, moved int) (RenumberResult, error) {
	if err := moveFromTemp(ctx, tx, vodID); err != nil {
		return RenumberResult{}, err
	}
	if err := restoreLineLabels(ctx, tx, vodID, lines, mapping); err != nil {
		return RenumberResult{}, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE vod SET legacy_sparse = 0, updated_at = NOW(3) WHERE id = ?", vodID); err != nil {
		return RenumberResult{}, fmt.Errorf("mysql: 清除 legacy_sparse 失败: %w", err)
	}
	return RenumberResult{VodID: vodID, Lines: len(lines), Moved: moved}, nil
}

// loadLegacyFlag 读作品并加行锁；不存在返回 ErrNotFound。
func loadLegacyFlag(ctx context.Context, tx *sql.Tx, vodID int) (bool, error) {
	var legacy bool
	err := tx.QueryRowContext(ctx,
		"SELECT legacy_sparse FROM vod WHERE id = ? AND deleted_at IS NULL FOR UPDATE", vodID).Scan(&legacy)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("mysql: 读取作品失败: %w", err)
	}
	return legacy, nil
}

// finishDenseTx 处理「已经稠密」：有 legacy_sparse 就清掉，否则视为无需重排。
func finishDenseTx(ctx context.Context, tx *sql.Tx, vodID int, legacy bool, lines int) (RenumberResult, error) {
	if !legacy {
		return RenumberResult{}, ErrAlreadyDense
	}
	if _, err := tx.ExecContext(ctx, "UPDATE vod SET legacy_sparse = 0 WHERE id = ?", vodID); err != nil {
		return RenumberResult{}, fmt.Errorf("mysql: 清除 legacy_sparse 失败: %w", err)
	}
	return RenumberResult{VodID: vodID, Lines: lines}, nil
}

// remapLines 在临时区里改 sid，并同步续播与弹幕的线路号。
func remapLines(ctx context.Context, tx *sql.Tx, vodID int, lines []lineInfo, mapping map[int]int) error {
	for _, ln := range lines {
		oldSid := ln.sid
		newSid := mapping[oldSid]
		if _, err := tx.ExecContext(ctx,
			"UPDATE vod_line SET sid = ? WHERE vod_id = 0 AND sid = ?", newSid, oldSid); err != nil {
			return fmt.Errorf("mysql: 重排线路失败: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE vod_episode SET source_index = ? WHERE vod_id = 0 AND source_index = ?", newSid, oldSid); err != nil {
			return fmt.Errorf("mysql: 重排剧集失败: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE play_log SET source_index = ? WHERE vod_id = ? AND source_index = ?", newSid, vodID, oldSid); err != nil {
			return fmt.Errorf("mysql: 重映射续播失败: %w", err)
		}
		if _, err := tx.ExecContext(ctx,
			"UPDATE danmaku SET vod_sid = ? WHERE vod_id = ? AND vod_sid = ?", newSid, vodID, oldSid); err != nil {
			return fmt.Errorf("mysql: 重映射弹幕失败: %w", err)
		}
	}
	return nil
}

// lineInfo 是重排前要保留下来的元数据（临时区会把 from_code 置空）。
type lineInfo struct {
	sid  int
	site int
	from string
}

// lineSids 返回该作品的线路（sid 升序），保留来源站与标签。
func lineSids(ctx context.Context, tx *sql.Tx, vodID int) ([]lineInfo, error) {
	rows, err := tx.QueryContext(ctx,
		"SELECT sid, source_site_id, from_code FROM vod_line WHERE vod_id = ? ORDER BY sid", vodID)
	if err != nil {
		return nil, fmt.Errorf("mysql: 读取线路失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []lineInfo
	for rows.Next() {
		var ln lineInfo
		if err := rows.Scan(&ln.sid, &ln.site, &ln.from); err != nil {
			return nil, fmt.Errorf("mysql: 扫描线路失败: %w", err)
		}
		out = append(out, ln)
	}
	return out, rows.Err()
}

// denseMapping 生成 old→0..n-1 的映射，并返回需要改号的条数。
func denseMapping(sids []int) (map[int]int, int) {
	sorted := append([]int(nil), sids...)
	sort.Ints(sorted)
	mapping := make(map[int]int, len(sorted))
	moved := 0
	for idx, sid := range sorted {
		mapping[sid] = idx
		if sid != idx {
			moved++
		}
	}
	return mapping, moved
}

// moveToTemp 把 vod_line / vod_episode 迁到临时 vod_id=0（sid 原样保留）。
// 调用方持有 merge:batch 锁且队列已暂停，0 不会被别的作品同时使用。
func moveToTemp(ctx context.Context, tx *sql.Tx, vodID int) error {
	// 临时区把 from_code 置空（from_key=@sid）避免同源重复标签在 vod_id=0 上撞唯一键；
	// 原标签在 lineInfo 里带着，迁回后再写回。
	if _, err := tx.ExecContext(ctx,
		"UPDATE vod_line SET vod_id = 0, from_code = '' WHERE vod_id = ?", vodID); err != nil {
		return fmt.Errorf("mysql: 迁移线路到临时区失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE vod_episode SET vod_id = 0 WHERE vod_id = ?", vodID); err != nil {
		return fmt.Errorf("mysql: 迁移剧集到临时区失败: %w", err)
	}
	return nil
}

// restoreLineLabels 迁回后恢复来源站与标签。
func restoreLineLabels(ctx context.Context, tx *sql.Tx, vodID int, lines []lineInfo, mapping map[int]int) error {
	for _, ln := range lines {
		if _, err := tx.ExecContext(ctx,
			"UPDATE vod_line SET source_site_id = ?, from_code = ? WHERE vod_id = ? AND sid = ?",
			ln.site, ln.from, vodID, mapping[ln.sid]); err != nil {
			return fmt.Errorf("mysql: 恢复线路标签失败: %w", err)
		}
	}
	return nil
}

func moveFromTemp(ctx context.Context, tx *sql.Tx, vodID int) error {
	if _, err := tx.ExecContext(ctx, "UPDATE vod_line SET vod_id = ? WHERE vod_id = 0", vodID); err != nil {
		return fmt.Errorf("mysql: 迁回线路失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE vod_episode SET vod_id = ? WHERE vod_id = 0", vodID); err != nil {
		return fmt.Errorf("mysql: 迁回剧集失败: %w", err)
	}
	return nil
}
