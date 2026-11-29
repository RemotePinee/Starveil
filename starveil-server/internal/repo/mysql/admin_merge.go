package mysql

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// 合并预检：只读，不取锁、不写审计。apply 会在事务内重算指纹，不一致就拒绝。
//
// 规则（与方案核对结论一致）：
//   - 只允许跨源合并：目标与任一被并作品不能共用 source_site_id；
//   - legacy_sparse 双向禁止；
//   - 已合并（merged_into 非空）或已删除的作品不能参与；
//   - 副源线路只追加：sid 从目标 max(sid)+1 起，硬上限 199；
//   - 指纹覆盖双方 updated_at、线路/剧集数、各引用表行数，用来发现 dry_run 之后的漂移。

// mergeRefTables 是合并时要统计/重映射的引用表（不含 vod_source/vod_line/vod_episode，
// 它们由合并逻辑单独处理）。
var mergeRefTables = []string{
	"home_block_vod", "topic_vod", "banner", "favorite", "danmaku", "comment",
	"play_log", "episode_unlock", "vod_facet_tag", "vod_play_daily", "ad_session",
	"trailer_cutout", "trailer_pick",
}

// MergePlan 是一次合并预检的完整结果。
type MergePlan struct {
	TargetVodID int          `json:"target_vod_id"`
	TargetName  string       `json:"target_name"`
	Merged      []MergedPlan `json:"merged"`
	// Blockers 是硬阻断（apply 直接拒绝）；Conflicts 是会被去重/覆盖的行数提示，
	// 属于预期代价，不阻止执行，但要展示给操作员。Code 供前端/HTTP 映射具体错误码。
	Blockers    []MergeBlocker `json:"blockers"`
	Conflicts   []string       `json:"conflicts"`
	Fingerprint string         `json:"fingerprint"`
	Totals      map[string]int `json:"refs_total"`
}

// MergeBlocker 是一条硬阻断，code 是稳定的机器可读标识。
type MergeBlocker struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// MergedPlan 是被并作品在这份计划里的分配。
type MergedPlan struct {
	VodID   int         `json:"vod_id"`
	Name    string      `json:"name"`
	SidBase int         `json:"sid_base"`
	SidMap  map[int]int `json:"sid_map"`
	// Reused 是本次复用的目标 retired 墓碑 sid（拆完再合时接管原位置）。
	Reused   []int          `json:"reused_sids"`
	Lines    int            `json:"lines"`
	Episodes int            `json:"episodes"`
	Refs     map[string]int `json:"refs"`
}

// MergePreflight 计算合并计划；不写任何东西。
func (r *AdminOpsRepo) MergePreflight(ctx context.Context, targetID int, mergedIDs []int) (MergePlan, error) {
	ids, err := normalizeMergeIDs(targetID, mergedIDs)
	if err != nil {
		return MergePlan{}, err
	}
	target, err := r.mergeTarget(ctx, targetID)
	if err != nil {
		return MergePlan{}, err
	}
	plan := MergePlan{
		TargetVodID: targetID, TargetName: target.name,
		Totals: make(map[string]int),
	}
	if target.legacy {
		plan.Blockers = append(plan.Blockers, MergeBlocker{
			Code: "legacy_sparse", Message: "目标作品是存量稀疏 sid，需先重排"})
	}
	nextSid := target.maxSid + 1
	targetSites := target.sites
	retired, err := r.retiredLines(ctx, targetID)
	if err != nil {
		return MergePlan{}, err
	}
	claimed := make(map[int]bool)
	var fp strings.Builder
	fmt.Fprintf(&fp, "t:%d;u:%s;max:%d;sites:%v;", targetID, target.updatedAt, target.maxSid, target.sites)
	for _, id := range ids {
		src, err := r.mergeSource(ctx, id)
		if err != nil {
			return MergePlan{}, err
		}
		mp := MergedPlan{VodID: id, Name: src.name, SidBase: nextSid, SidMap: make(map[int]int)}
		if src.legacy {
			plan.Blockers = append(plan.Blockers, MergeBlocker{
				Code: "legacy_sparse", Message: fmt.Sprintf("vod:%d 是存量稀疏 sid，需先重排", id)})
		}
		if len(src.sids) == 0 {
			plan.Blockers = append(plan.Blockers, MergeBlocker{
				Code: "no_lines", Message: fmt.Sprintf("vod:%d 没有任何线路", id)})
		}
		for _, ln := range src.lines {
			if ts := claimRetired(retired, claimed, ln); ts != nil {
				mp.SidMap[ln.sid] = ts.sid
				mp.Reused = append(mp.Reused, ts.sid)
				continue
			}
			if nextSid >= maxSidPerVod {
				plan.Blockers = append(plan.Blockers, MergeBlocker{
					Code: "sid_limit_exceeded", Message: "线路数会超过 200 上限"})
				break
			}
			mp.SidMap[ln.sid] = nextSid
			nextSid++
		}
		mp.Lines = len(src.sids)
		mp.Episodes = src.episodes
		mp.Refs, err = r.mergeRefCounts(ctx, id)
		if err != nil {
			return MergePlan{}, err
		}
		for table, n := range mp.Refs {
			plan.Totals[table] += n
		}
		if overlaps(targetSites, src.sites) {
			plan.Blockers = append(plan.Blockers, MergeBlocker{
				Code: "same_source", Message: fmt.Sprintf("vod:%d 与目标共用采集源", id)})
		}
		conflicts, err := r.mergeConflicts(ctx, targetID, id)
		if err != nil {
			return MergePlan{}, err
		}
		plan.Conflicts = append(plan.Conflicts, conflicts...)
		plan.Merged = append(plan.Merged, mp)
		fmt.Fprintf(&fp, "m:%d;u:%s;l:%d;e:%d;sites:%v;reused:%v;", id, src.updatedAt, mp.Lines, mp.Episodes, src.sites, mp.Reused)
		appendRefs(&fp, mp.Refs)
	}
	sum := sha256.Sum256([]byte(fp.String()))
	plan.Fingerprint = hex.EncodeToString(sum[:])
	sort.Slice(plan.Blockers, func(i, j int) bool { return plan.Blockers[i].Code < plan.Blockers[j].Code })
	sort.Strings(plan.Conflicts)
	return plan, nil
}

// mergeTarget 读取目标作品的约束状态与现有线路。
type mergeTargetRow struct {
	name      string
	status    string
	deleted   bool
	merged    sql.NullInt64
	legacy    bool
	maxSid    int
	updatedAt string
	sites     []int
}

func (r *AdminOpsRepo) mergeTarget(ctx context.Context, id int) (mergeTargetRow, error) {
	var t mergeTargetRow
	err := r.db.db.QueryRowContext(ctx, `SELECT name, status, deleted_at IS NOT NULL,
 merged_into, legacy_sparse, COALESCE((SELECT MAX(sid) FROM vod_line WHERE vod_id = v.id), -1),
 updated_at
 FROM vod v WHERE id = ?`, id).Scan(&t.name, &t.status, &t.deleted, &t.merged, &t.legacy, &t.maxSid, &t.updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	if err != nil {
		return t, fmt.Errorf("mysql: 读取合并目标失败: %w", err)
	}
	if t.deleted || t.merged.Valid {
		return t, fmt.Errorf("%w: 目标作品不可合并（已删/已合并）", ErrMergeBlocked)
	}
	t.sites, err = r.activeSourceSites(ctx, id)
	if err != nil {
		return t, err
	}
	return t, nil
}

// mergeLine 是被并作品的一条线路（用于匹配目标上的 retired 墓碑）。
type mergeLine struct {
	sid  int
	site int
	from string
}

// mergeSourceRow 是被并作品的线路与来源信息。
type mergeSourceRow struct {
	lines     []mergeLine
	name      string
	legacy    bool
	sids      []int
	episodes  int
	updatedAt string
	sites     []int
}

func (r *AdminOpsRepo) mergeSource(ctx context.Context, id int) (mergeSourceRow, error) {
	var s mergeSourceRow
	var deleted bool
	var merged sql.NullInt64
	err := r.db.db.QueryRowContext(ctx, `SELECT name, deleted_at IS NOT NULL, merged_into,
 legacy_sparse, updated_at FROM vod WHERE id = ?`, id).Scan(&s.name, &deleted, &merged, &s.legacy, &s.updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return s, fmt.Errorf("vod:%d 不存在: %w", id, ErrNotFound)
	}
	if err != nil {
		return s, fmt.Errorf("mysql: 读取被并作品失败: %w", err)
	}
	if deleted || merged.Valid {
		return s, fmt.Errorf("%w: vod:%d 不可合并（已删/已合并）", ErrMergeBlocked, id)
	}
	s.sites, err = r.activeSourceSites(ctx, id)
	if err != nil {
		return s, err
	}
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT sid, source_site_id, from_code FROM vod_line WHERE vod_id = ? ORDER BY sid", id)
	if err != nil {
		return s, fmt.Errorf("mysql: 读取被并线路失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var ln mergeLine
		if err := rows.Scan(&ln.sid, &ln.site, &ln.from); err != nil {
			return s, fmt.Errorf("mysql: 扫描被并线路失败: %w", err)
		}
		s.lines = append(s.lines, ln)
		s.sids = append(s.sids, ln.sid)
	}
	if err := rows.Err(); err != nil {
		return s, fmt.Errorf("mysql: 遍历被并线路失败: %w", err)
	}
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM vod_episode WHERE vod_id = ?", id).Scan(&s.episodes); err != nil {
		return s, fmt.Errorf("mysql: 统计被并剧集失败: %w", err)
	}
	return s, nil
}

// activeSourceSites 返回该作品 active 绑定涉及的全部采集源。
func (r *AdminOpsRepo) activeSourceSites(ctx context.Context, vodID int) ([]int, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT DISTINCT source_site_id FROM vod_source WHERE vod_id = ? AND status = 'active'", vodID)
	if err != nil {
		return nil, fmt.Errorf("mysql: 读取源绑定失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("mysql: 扫描源绑定失败: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历源绑定失败: %w", err)
	}
	return out, nil
}

// mergeRefCounts 统计被并作品在各引用表的行数（合并时它们要么搬、要么去重）。
func (r *AdminOpsRepo) mergeRefCounts(ctx context.Context, vodID int) (map[string]int, error) {
	out := make(map[string]int, len(mergeRefTables))
	for _, table := range mergeRefTables {
		var n int
		//nolint:gosec // 表名来自本文件的固定清单
		if err := r.db.db.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM "+table+" WHERE vod_id = ?", vodID).Scan(&n); err != nil {
			return nil, fmt.Errorf("mysql: 统计 %s 失败: %w", table, err)
		}
		out[table] = n
	}
	return out, nil
}

// appendRefs 把引用计数写进指纹，顺序固定。
func appendRefs(b *strings.Builder, refs map[string]int) {
	keys := make([]string, 0, len(refs))
	for k := range refs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.WriteString(k + ":" + strconv.Itoa(refs[k]) + ",")
	}
}

// normalizeMergeIDs 去重、排除目标、限制批量大小并保持稳定顺序。
func normalizeMergeIDs(targetID int, ids []int) ([]int, error) {
	seen := make(map[int]struct{}, len(ids))
	out := make([]int, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || id == targetID {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: 没有被并作品", ErrWeakMergeInput)
	}
	if len(out) > 20 {
		return nil, fmt.Errorf("%w: 单次最多合并 20 部", ErrWeakMergeInput)
	}
	sort.Ints(out)
	return out, nil
}

func overlaps(a, b []int) bool {
	set := make(map[int]struct{}, len(a))
	for _, v := range a {
		set[v] = struct{}{}
	}
	for _, v := range b {
		if _, ok := set[v]; ok {
			return true
		}
	}
	return false
}

// retiredLine 是目标作品上可复用的 retired 线路。
type retiredLine struct {
	sid  int
	site int
	from string
}

// retiredLines 读出目标作品的全部 retired 线路（拆完再合时复用它们的 sid）。
func (r *AdminOpsRepo) retiredLines(ctx context.Context, vodID int) ([]retiredLine, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT sid, source_site_id, from_code
 FROM vod_line WHERE vod_id = ? AND status = 'retired' ORDER BY sid`, vodID)
	if err != nil {
		return nil, fmt.Errorf("mysql: 读取退役线路失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []retiredLine
	for rows.Next() {
		var ln retiredLine
		if err := rows.Scan(&ln.sid, &ln.site, &ln.from); err != nil {
			return nil, fmt.Errorf("mysql: 扫描退役线路失败: %w", err)
		}
		out = append(out, ln)
	}
	return out, rows.Err()
}

// claimRetired 为目标作品的一条源线路匹配未占用的墓碑（来源站 + 标签；空标签按空匹配）。
func claimRetired(retired []retiredLine, claimed map[int]bool, ln mergeLine) *retiredLine {
	for i := range retired {
		ts := &retired[i]
		if claimed[ts.sid] || ts.site != ln.site {
			continue
		}
		if !strings.EqualFold(ts.from, ln.from) {
			continue
		}
		if ts.from == "" && ln.from != "" {
			continue
		}
		claimed[ts.sid] = true
		return ts
	}
	return nil
}
