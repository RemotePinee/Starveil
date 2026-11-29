package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
)

// 拆分：把一次合并还原成「结构 + 归档的个人数据」。存活行留在目标（方案已定，
// 播放/收藏的合并后新增记录不判归属）；目标上的线路留成 retired 墓碑，保证 sid 稠密。

// ErrAlreadySplit 表示这条合并记录已经拆过。
var ErrAlreadySplit = errors.New("mysql: 该合并已拆分")

// MergeSplit 按 merge_id 拆分（一个 merge_id = 一对 target/merged）。
func (r *AdminOpsRepo) MergeSplit(ctx context.Context, mergeID int64, operator string) (int, error) {
	release, tx, logRow, err := r.beginSplit(ctx, mergeID)
	if err != nil {
		return 0, err
	}
	defer release()
	defer func() { _ = tx.Rollback() }()

	if err := applySplitPhases(ctx, tx, mergeID, logRow); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE vod_merge_log SET split_at = NOW(3), split_operator = ?
 WHERE id = ?`, operator, mergeID); err != nil {
		return 0, fmt.Errorf("mysql: 记录拆分失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("mysql: 提交拆分失败: %w", err)
	}
	return logRow.merged, nil
}

// beginSplit 做链检查、拿命名锁、开事务并锁住合并行与双方作品行。
func (r *AdminOpsRepo) beginSplit(ctx context.Context, mergeID int64) (func(), *sql.Tx, lockedMergeLog, error) {
	header, err := r.mergeLogHeader(ctx, mergeID)
	if err != nil {
		return nil, nil, lockedMergeLog{}, err
	}
	if header.splitAt.Valid {
		return nil, nil, lockedMergeLog{}, ErrAlreadySplit
	}
	if err := r.assertNoChain(ctx, header.target, header.merged); err != nil {
		return nil, nil, lockedMergeLog{}, err
	}
	release, err := r.lockMerge(ctx, header.target, []int{header.merged})
	if err != nil {
		return nil, nil, lockedMergeLog{}, err
	}
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		release()
		return nil, nil, lockedMergeLog{}, fmt.Errorf("mysql: 开启拆分事务失败: %w", err)
	}
	logRow, err := lockMergeLog(ctx, tx, mergeID)
	if err != nil {
		release()
		_ = tx.Rollback()
		return nil, nil, lockedMergeLog{}, err
	}
	if logRow.splitAt.Valid {
		release()
		_ = tx.Rollback()
		return nil, nil, lockedMergeLog{}, ErrAlreadySplit
	}
	if err := lockVodRows(ctx, tx, []int{logRow.target, logRow.merged}); err != nil {
		release()
		_ = tx.Rollback()
		return nil, nil, lockedMergeLog{}, err
	}
	return release, tx, logRow, nil
}

// applySplitPhases 执行结构还原、归档回插与热度回退（不含拆分记录本身）。
func applySplitPhases(ctx context.Context, tx *sql.Tx, mergeID int64, logRow lockedMergeLog) error {
	sidMap, err := decodeSidMap(logRow.sidMap)
	if err != nil {
		return err
	}
	if err := splitLines(ctx, tx, logRow.target, logRow.merged, sidMap); err != nil {
		return err
	}
	if err := restoreSourceBindings(ctx, tx, logRow.target, logRow.merged, sidMap); err != nil {
		return err
	}
	if err := restoreArchivedRefs(ctx, tx, mergeID, logRow.merged); err != nil {
		return err
	}
	if err := splitHits(ctx, tx, logRow); err != nil {
		return err
	}
	if err := restoreVodRow(ctx, tx, logRow.merged); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE vod SET updated_at = NOW(3) WHERE id = ?`, logRow.target)
	return wrapMoveErr(err, "目标更新时间")
}

// restoreVodRow 把源作品从软删状态恢复，并尽量写回可用的主绑定源键。
func restoreVodRow(ctx context.Context, tx *sql.Tx, merged int) error {
	siteID, sourceVodID, err := primaryBinding(ctx, tx, merged)
	if err != nil {
		return err
	}
	if siteID > 0 && sourceVodID != "" {
		_, err = tx.ExecContext(ctx, `UPDATE vod SET deleted_at = NULL, merged_into = NULL,
 source_site_id = ?, source_vod_id = ? WHERE id = ?`, siteID, sourceVodID, merged)
		return wrapMoveErr(err, "恢复源作品")
	}
	// 没有可用绑定：源键保持 (0, NULL)，避免与已有 (0,'') 行撞 uk。
	_, err = tx.ExecContext(ctx, `UPDATE vod SET deleted_at = NULL, merged_into = NULL,
 source_site_id = 0, source_vod_id = NULL WHERE id = ?`, merged)
	return wrapMoveErr(err, "恢复源作品")
}

// mergeLogHeader 只读一次合并记录，用来拿锁与链检查。
type mergeLogHeader struct {
	target  int
	merged  int
	splitAt sql.NullTime
}

func (r *AdminOpsRepo) mergeLogHeader(ctx context.Context, mergeID int64) (mergeLogHeader, error) {
	var h mergeLogHeader
	err := r.db.db.QueryRowContext(ctx,
		"SELECT target_vod_id, merged_vod_id, split_at FROM vod_merge_log WHERE id = ?", mergeID).
		Scan(&h.target, &h.merged, &h.splitAt)
	if errors.Is(err, sql.ErrNoRows) {
		return h, ErrNotFound
	}
	if err != nil {
		return h, fmt.Errorf("mysql: 读取合并记录失败: %w", err)
	}
	return h, nil
}

// assertNoChain 拒绝「目标后来又被合并」的链式拆分（4417）。
func (r *AdminOpsRepo) assertNoChain(ctx context.Context, target, merged int) error {
	var chain sql.NullInt64
	err := r.db.db.QueryRowContext(ctx, "SELECT merged_into FROM vod WHERE id = ?", target).Scan(&chain)
	if err != nil {
		return fmt.Errorf("mysql: 读取合并链失败: %w", err)
	}
	if chain.Valid {
		return fmt.Errorf("%w: 目标作品已被二次合并", ErrMergeChain)
	}
	var later int
	if err := r.db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM vod_merge_log
 WHERE merged_vod_id = ? AND split_at IS NULL`, target).Scan(&later); err != nil {
		return fmt.Errorf("mysql: 统计合并链失败: %w", err)
	}
	if later > 0 {
		return fmt.Errorf("%w: 目标作品在别的合并里是被并方", ErrMergeChain)
	}
	_ = merged
	return nil
}

// lockedMergeLog 是拆分时在事务里锁住的一行。
type lockedMergeLog struct {
	target     int
	merged     int
	sidMap     []byte
	hitsBefore int
	hitsAfter  int
	splitAt    sql.NullTime
}

func lockMergeLog(ctx context.Context, tx *sql.Tx, mergeID int64) (lockedMergeLog, error) {
	var row lockedMergeLog
	err := tx.QueryRowContext(ctx, `SELECT target_vod_id, merged_vod_id, sid_map,
 hits_before, hits_after, split_at FROM vod_merge_log WHERE id = ? FOR UPDATE`, mergeID).
		Scan(&row.target, &row.merged, &row.sidMap, &row.hitsBefore, &row.hitsAfter, &row.splitAt)
	if errors.Is(err, sql.ErrNoRows) {
		return row, ErrNotFound
	}
	if err != nil {
		return row, fmt.Errorf("mysql: 锁定合并记录失败: %w", err)
	}
	return row, nil
}

// primaryBinding 取源作品当前的主绑定，用来恢复 vod 行的源键。
// 必须在绑定迁回之后调用（迁移前这些行还挂在目标上）。
func primaryBinding(ctx context.Context, tx *sql.Tx, vodID int) (int, string, error) {
	var siteID int
	var svid sql.NullString
	err := tx.QueryRowContext(ctx, `SELECT source_site_id, source_vod_id FROM vod_source
 WHERE vod_id = ? AND status = 'active' ORDER BY priority ASC, id ASC LIMIT 1`, vodID).
		Scan(&siteID, &svid)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", nil
	}
	if err != nil {
		return 0, "", fmt.Errorf("mysql: 读取源绑定失败: %w", err)
	}
	return siteID, svid.String, nil
}

func decodeSidMap(raw []byte) (map[int]int, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var strMap map[string]int
	if err := json.Unmarshal(raw, &strMap); err != nil {
		return nil, fmt.Errorf("mysql: 解析 sid_map 失败: %w", err)
	}
	out := make(map[int]int, len(strMap))
	for k, v := range strMap {
		var old int
		if _, err := fmt.Sscanf(k, "%d", &old); err != nil {
			return nil, fmt.Errorf("mysql: sid_map 键非法: %q", k)
		}
		out[old] = v
	}
	return out, nil
}

// splitLines 把剧集搬回源作品，目标线路留 retired 墓碑（sid 不回收、不留洞）。
func splitLines(ctx context.Context, tx *sql.Tx, target, merged int, sidMap map[int]int) error {
	olds := make([]int, 0, len(sidMap))
	for old := range sidMap {
		olds = append(olds, old)
	}
	sort.Ints(olds)
	for _, oldSid := range olds {
		newSid := sidMap[oldSid]
		if _, err := tx.ExecContext(ctx, `INSERT INTO vod_line (vod_id, sid, source_site_id, from_code)
 SELECT ?, ?, source_site_id, from_code FROM vod_line WHERE vod_id = ? AND sid = ?`,
			merged, oldSid, target, newSid); err != nil {
			return fmt.Errorf("mysql: 恢复线路失败: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE vod_episode SET vod_id = ?, source_index = ?
 WHERE vod_id = ? AND source_index = ?`, merged, oldSid, target, newSid); err != nil {
			return fmt.Errorf("mysql: 迁回剧集失败: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE danmaku SET vod_id = ?, vod_sid = ?
 WHERE vod_id = ? AND vod_sid = ?`, merged, oldSid, target, newSid); err != nil {
			return fmt.Errorf("mysql: 迁回弹幕失败: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE vod_line SET status = 'retired'
 WHERE vod_id = ? AND sid = ?`, target, newSid); err != nil {
			return fmt.Errorf("mysql: 标记墓碑线路失败: %w", err)
		}
	}
	return nil
}

// restoreSourceBindings 把该源站的全部绑定迁回源作品（跨源合并保证目标原本没有这些源）。
func restoreSourceBindings(ctx context.Context, tx *sql.Tx, target, merged int, sidMap map[int]int) error {
	sites, err := splitSourceSites(ctx, tx, target, sidMap)
	if err != nil {
		return err
	}
	for _, site := range sites {
		if _, err := tx.ExecContext(ctx, `UPDATE vod_source SET vod_id = ?
 WHERE vod_id = ? AND source_site_id = ?`, merged, target, site); err != nil {
			return fmt.Errorf("mysql: 迁回源绑定失败: %w", err)
		}
	}
	return nil
}

func splitSourceSites(ctx context.Context, tx *sql.Tx, target int, sidMap map[int]int) ([]int, error) {
	set := make(map[int]struct{}, len(sidMap))
	for _, newSid := range sidMap {
		var site int
		err := tx.QueryRowContext(ctx,
			"SELECT source_site_id FROM vod_line WHERE vod_id = ? AND sid = ?", target, newSid).Scan(&site)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("mysql: 读取线路来源失败: %w", err)
		}
		set[site] = struct{}{}
	}
	out := make([]int, 0, len(set))
	for site := range set {
		out = append(out, site)
	}
	sort.Ints(out)
	return out, nil
}

// restoreArchivedRefs 把合并时删掉的冲突行插回源作品（存活行不动）。
func restoreArchivedRefs(ctx context.Context, tx *sql.Tx, mergeID int64, merged int) error {
	statements := []string{
		`INSERT IGNORE INTO favorite (id, account_id, vod_id, created_at)
 SELECT JSON_EXTRACT(row_json,'$.id'), JSON_EXTRACT(row_json,'$.account_id'), ?, JSON_EXTRACT(row_json,'$.created_at')
 FROM vod_merge_ref WHERE merge_id = ? AND JSON_EXTRACT(row_json,'$.vod_id') = ? AND table_name = 'favorite'`,
		`INSERT IGNORE INTO play_log (id, account_id, vod_id, source_index, episode_no, position_seconds, updated_at)
 SELECT JSON_EXTRACT(row_json,'$.id'), JSON_EXTRACT(row_json,'$.account_id'), ?,
 JSON_EXTRACT(row_json,'$.source_index'), JSON_EXTRACT(row_json,'$.episode_no'),
 JSON_EXTRACT(row_json,'$.position_seconds'), JSON_EXTRACT(row_json,'$.updated_at')
 FROM vod_merge_ref WHERE merge_id = ? AND JSON_EXTRACT(row_json,'$.vod_id') = ? AND table_name = 'play_log'`,
		`INSERT IGNORE INTO episode_unlock (id, account_id, vod_id, episode_no, source, created_at)
 SELECT JSON_EXTRACT(row_json,'$.id'), JSON_EXTRACT(row_json,'$.account_id'), ?,
 JSON_EXTRACT(row_json,'$.episode_no'), JSON_EXTRACT(row_json,'$.source'), JSON_EXTRACT(row_json,'$.created_at')
 FROM vod_merge_ref WHERE merge_id = ? AND JSON_EXTRACT(row_json,'$.vod_id') = ? AND table_name = 'episode_unlock'`,
		`INSERT IGNORE INTO home_block_vod (id, block_id, vod_id, sort)
 SELECT JSON_EXTRACT(row_json,'$.id'), JSON_EXTRACT(row_json,'$.block_id'), ?,
 JSON_EXTRACT(row_json,'$.sort')
 FROM vod_merge_ref WHERE merge_id = ? AND JSON_EXTRACT(row_json,'$.vod_id') = ? AND table_name = 'home_block_vod'`,
		`INSERT IGNORE INTO topic_vod (id, topic_id, vod_id, sort)
 SELECT JSON_EXTRACT(row_json,'$.id'), JSON_EXTRACT(row_json,'$.topic_id'), ?,
 JSON_EXTRACT(row_json,'$.sort')
 FROM vod_merge_ref WHERE merge_id = ? AND JSON_EXTRACT(row_json,'$.vod_id') = ? AND table_name = 'topic_vod'`,
		`INSERT IGNORE INTO trailer_cutout (vod_id, url, source, width, height, updated_at)
 SELECT ?, JSON_UNQUOTE(JSON_EXTRACT(row_json,'$.url')), JSON_UNQUOTE(JSON_EXTRACT(row_json,'$.source')),
 JSON_EXTRACT(row_json,'$.width'), JSON_EXTRACT(row_json,'$.height'), JSON_EXTRACT(row_json,'$.updated_at')
 FROM vod_merge_ref WHERE merge_id = ? AND JSON_EXTRACT(row_json,'$.vod_id') = ? AND table_name = 'trailer_cutout'`,
		`INSERT IGNORE INTO trailer_pick (vod_id, sort, created_at)
 SELECT ?, JSON_EXTRACT(row_json,'$.sort'), JSON_EXTRACT(row_json,'$.created_at')
 FROM vod_merge_ref WHERE merge_id = ? AND JSON_EXTRACT(row_json,'$.vod_id') = ? AND table_name = 'trailer_pick'`,
	}
	for _, sqlText := range statements {
		if _, err := tx.ExecContext(ctx, sqlText, merged, mergeID, merged); err != nil {
			return fmt.Errorf("mysql: 恢复归档引用失败: %w", err)
		}
	}
	return nil
}

// splitHits 把目标的热度减回合并前的值，源作品取回自己的部分。
func splitHits(ctx context.Context, tx *sql.Tx, row lockedMergeLog) error {
	sourceHits := row.hitsAfter - row.hitsBefore
	if sourceHits < 0 {
		sourceHits = 0
	}
	if _, err := tx.ExecContext(ctx, `UPDATE vod SET hits = GREATEST(CAST(hits AS SIGNED) - ?, 0)
 WHERE id = ?`, sourceHits, row.target); err != nil {
		return fmt.Errorf("mysql: 回退目标热度失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE vod SET hits = ? WHERE id = ?", sourceHits, row.merged); err != nil {
		return fmt.Errorf("mysql: 恢复源热度失败: %w", err)
	}
	return nil
}
