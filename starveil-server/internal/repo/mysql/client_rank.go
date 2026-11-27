package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"time"
)

// 客户端榜单：热度 = **时间窗内的播放次数**（`vod_play_daily` 按天累计求和）。
//
// 兼容 MySQL 5.7 与 8.0：分类树展开与跨分类截断在 Go 侧完成，不依赖 WITH RECURSIVE 与窗口函数。
// 同时禁止对 32 万行 vod 做 `LEFT JOIN vod_play_daily ... GROUP BY ... ORDER BY SUM(...)`：
// 改为「只统计 vod_play_daily 里真有播放的影片 + 用分类覆盖索引按 hits/score/year/id 倒序补齐 0 播放条目」，
// 让全站分类榜从 15 秒超时降到几毫秒。

// RankRow 是榜单条目；Hits 是**该时间窗内的播放次数**（总榜即全量求和）。
type RankRow struct {
	VodID   int     `json:"vod_id"`
	Name    string  `json:"vod_name"`
	Poster  string  `json:"vod_pic"`
	Remarks string  `json:"vod_remarks"`
	Hits    int     `json:"vod_hits"`
	Score   float64 `json:"vod_score"`
}

// RankGroupRow 是榜单里的一个分类分组。
type RankGroupRow struct {
	TypeID   int       `json:"vod_type_id"`
	TypeName string    `json:"vod_type_name"`
	Vods     []RankRow `json:"vod_list"`
}

type rootCategory struct {
	id   int
	name string
}

type rankRootBucket struct {
	rootID   int
	rootName string
	catIDs   []int
	plays    int
}

const maxCategoryTreeDepth = 32

func heatSinceSQL(column string, days int) (string, []any) {
	if days <= 0 {
		return "", nil
	}
	return " AND " + column + " > CURDATE() - INTERVAL ? DAY", []any{days}
}

func categoryRoots(ctx context.Context, db *sql.DB) (map[int]rootCategory, error) {
	rows, err := db.QueryContext(ctx, "SELECT id, COALESCE(parent_id, 0), name FROM category")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询分类树失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	parents := make(map[int]int, 64)
	names := make(map[int]string, 64)
	for rows.Next() {
		var (
			id, pid int
			name    string
		)
		if err := rows.Scan(&id, &pid, &name); err != nil {
			return nil, fmt.Errorf("mysql: 扫描分类树失败: %w", err)
		}
		parents[id] = pid
		names[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("mysql: 遍历分类树失败: %w", err)
	}
	return resolveCategoryRoots(parents, names), nil
}

func resolveCategoryRoots(parents map[int]int, names map[int]string) map[int]rootCategory {
	out := make(map[int]rootCategory, len(parents))
	for id := range parents {
		if root, ok := traceRootCategory(id, parents, names); ok {
			out[id] = root
		}
	}
	return out
}

func traceRootCategory(start int, parents map[int]int, names map[int]string) (rootCategory, bool) {
	cur := start
	for step := 0; step < maxCategoryTreeDepth; step++ {
		pid, exists := parents[cur]
		if !exists {
			return rootCategory{}, false
		}
		if pid <= 0 {
			return rootCategory{id: cur, name: names[cur]}, true
		}
		cur = pid
	}
	return rootCategory{}, false
}

func rootChildIDs(roots map[int]rootCategory, categoryID int) []int {
	ids := make([]int, 0, len(roots))
	for cid, rc := range roots {
		if categoryID <= 0 || rc.id == categoryID {
			ids = append(ids, cid)
		}
	}
	sort.Ints(ids)
	return ids
}

// TopByHeat 按播放热度取榜；categoryID=0 为全站榜，否则是**根分类 id**（含全部子分类）。
func (r *VodRepo) TopByHeat(ctx context.Context, categoryID, limit, offset, days int) ([]RankRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	roots, err := categoryRoots(ctx, r.db.db)
	if err != nil {
		return nil, err
	}
	catIDs := rootChildIDs(roots, categoryID)
	if len(catIDs) == 0 {
		return []RankRow{}, nil
	}

	sqlText, args := buildTopByHeatQuery(catIDs, days, limit, offset)
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询榜单失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanTopHeatRows(rows, limit)
}

func buildTopByHeatQuery(catIDs []int, days, limit, offset int) (string, []any) {
	args := make([]any, 0, len(catIDs)+3)
	for _, cid := range catIDs {
		args = append(args, cid)
	}
	where := "v.deleted_at IS NULL AND v.status = 'published' AND v.category_id IN (" + placeholders(len(catIDs)) + ")"
	if clause, sinceArgs := heatSinceSQL("d.day", days); clause != "" {
		where += clause
		args = append(args, sinceArgs...)
	}
	args = append(args, limit, offset)

	//nolint:gosec // 只拼常量片段与 placeholders，实际值全部走参数
	sqlText := `SELECT v.id, v.name, v.poster, v.remarks, v.score, SUM(d.plays) AS heat
FROM vod_play_daily d
JOIN vod v ON v.id = d.vod_id
WHERE ` + where + `
GROUP BY v.id, v.name, v.poster, v.remarks, v.score
ORDER BY heat DESC, v.id DESC LIMIT ? OFFSET ?`
	return sqlText, args
}

func scanTopHeatRows(rows *sql.Rows, limit int) ([]RankRow, error) {
	out := make([]RankRow, 0, limit)
	for rows.Next() {
		var it RankRow
		if err := rows.Scan(&it.VodID, &it.Name, &it.Poster, &it.Remarks, &it.Score, &it.Hits); err != nil {
			return nil, fmt.Errorf("mysql: 扫描榜单失败: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// RankCatalog 返回按**一级分类**分组的榜单：每组下取播放次数前 perCategory 部。
func (r *VodRepo) RankCatalog(
	ctx context.Context, categoryLimit, perCategory, days int,
) ([]RankGroupRow, error) {
	if categoryLimit <= 0 || categoryLimit > 30 {
		categoryLimit = 12
	}
	if perCategory <= 0 || perCategory > 20 {
		perCategory = 10
	}
	roots, err := categoryRoots(ctx, r.db.db)
	if err != nil {
		return nil, err
	}
	catTotals, err := r.rankCategoryTotals(ctx, days)
	if err != nil {
		return nil, err
	}
	buckets := topRootBuckets(roots, catTotals, categoryLimit)
	out := make([]RankGroupRow, 0, len(buckets))
	for _, b := range buckets {
		vods, err := r.rankRootVods(ctx, b.catIDs, perCategory, days)
		if err != nil {
			return nil, err
		}
		out = append(out, RankGroupRow{TypeID: b.rootID, TypeName: b.rootName, Vods: vods})
	}
	return out, nil
}

// rankCategoryTotals 分两步汇总「有已发布影片的分类 → 窗口内播放量」：
//  1. 遍历 category（几十行），用 EXISTS(... LIMIT 1) 探测哪些分类有已发布影片；
//  2. 从 vod_play_daily 内联聚合播放量（只触达真正有播放记录的行）。
//
// 这样即使 vod 有几十万行、vod_play_daily 为空，也只需几十次点查 + 零全表扫。
func (r *VodRepo) rankCategoryTotals(ctx context.Context, days int) (map[int]int, error) {
	totals := make(map[int]int, 64)
	rows, err := r.db.db.QueryContext(ctx, `SELECT c.id FROM category c
WHERE EXISTS (
 SELECT 1 FROM vod v
 WHERE v.status = 'published' AND v.deleted_at IS NULL AND v.category_id = c.id
 LIMIT 1
)`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询有效分类失败: %w", err)
	}
	for rows.Next() {
		var catID int
		if err := rows.Scan(&catID); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("mysql: 扫描有效分类失败: %w", err)
		}
		totals[catID] = 0
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("mysql: 遍历有效分类失败: %w", err)
	}
	_ = rows.Close()

	playSQL, playArgs := buildRankPlayTotalsQuery(days)
	playRows, err := r.db.db.QueryContext(ctx, playSQL, playArgs...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询分类播放汇总失败: %w", err)
	}
	defer func() { _ = playRows.Close() }()

	for playRows.Next() {
		var catID, plays int
		if err := playRows.Scan(&catID, &plays); err != nil {
			return nil, fmt.Errorf("mysql: 扫描分类榜汇总失败: %w", err)
		}
		if _, ok := totals[catID]; ok {
			totals[catID] += plays
		}
	}
	return totals, playRows.Err()
}

func buildRankPlayTotalsQuery(days int) (string, []any) {
	where := "v.deleted_at IS NULL AND v.status = 'published'"
	var args []any
	if clause, sinceArgs := heatSinceSQL("d.day", days); clause != "" {
		where += clause
		args = append(args, sinceArgs...)
	}
	//nolint:gosec // 只拼常量时间窗片段，时间窗参数走占位符
	sqlText := `SELECT v.category_id, SUM(d.plays) AS cat_plays
FROM vod_play_daily d
JOIN vod v ON v.id = d.vod_id
WHERE ` + where + `
GROUP BY v.category_id`
	return sqlText, args
}

func topRootBuckets(
	roots map[int]rootCategory, catTotals map[int]int, categoryLimit int,
) []rankRootBucket {
	byRoot := make(map[int]*rankRootBucket, len(roots))
	for catID, plays := range catTotals {
		rc, ok := roots[catID]
		if !ok {
			continue
		}
		b := byRoot[rc.id]
		if b == nil {
			b = &rankRootBucket{rootID: rc.id, rootName: rc.name}
			byRoot[rc.id] = b
		}
		b.catIDs = append(b.catIDs, catID)
		b.plays += plays
	}
	buckets := make([]rankRootBucket, 0, len(byRoot))
	for _, b := range byRoot {
		sort.Ints(b.catIDs)
		buckets = append(buckets, *b)
	}
	sort.Slice(buckets, func(i, j int) bool {
		if buckets[i].plays != buckets[j].plays {
			return buckets[i].plays > buckets[j].plays
		}
		return buckets[i].rootID < buckets[j].rootID
	})
	if len(buckets) > categoryLimit {
		buckets = buckets[:categoryLimit]
	}
	return buckets
}

func (r *VodRepo) rankRootVods(ctx context.Context, catIDs []int, perCategory, days int) ([]RankRow, error) {
	if len(catIDs) == 0 {
		return []RankRow{}, nil
	}
	vods, seen, err := r.queryPlayedRootVods(ctx, catIDs, perCategory, days)
	if err != nil {
		return nil, err
	}
	if len(vods) >= perCategory {
		return vods[:perCategory], nil
	}
	return r.fillZeroPlayRootVods(ctx, catIDs, perCategory, vods, seen)
}

func (r *VodRepo) queryPlayedRootVods(
	ctx context.Context, catIDs []int, perCategory, days int,
) ([]RankRow, map[int]bool, error) {
	sqlText, args := buildRankRootVodsQuery(catIDs, perCategory, days)
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, nil, fmt.Errorf("mysql: 查询分类榜失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	vods := make([]RankRow, 0, perCategory)
	seen := make(map[int]bool, perCategory)
	for rows.Next() {
		var it RankRow
		if err := rows.Scan(&it.VodID, &it.Name, &it.Poster, &it.Remarks, &it.Score, &it.Hits); err != nil {
			return nil, nil, fmt.Errorf("mysql: 扫描分类榜失败: %w", err)
		}
		seen[it.VodID] = true
		vods = append(vods, it)
	}
	return vods, seen, rows.Err()
}

func (r *VodRepo) fillZeroPlayRootVods(
	ctx context.Context, catIDs []int, perCategory int, vods []RankRow, seen map[int]bool,
) ([]RankRow, error) {
	need := perCategory - len(vods)
	if need <= 0 {
		return vods, nil
	}
	// 每条子分类多取若干倍候选用以跳过极少数异常年份（如 2066/209）与无海报条目，
	// 仍只命中 (category_id, status, deleted_at, hits, score, year, id) 索引尾部几十行。
	branchLimit := max(perCategory*3, 36)
	outerLimit := max(perCategory*5, 70)
	sqlText, args := buildRankFallbackVodsQuery(catIDs, branchLimit, outerLimit)
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 补齐分类榜失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	candidates, err := scanFallbackCandidates(rows, outerLimit)
	if err != nil {
		return nil, err
	}
	return pickFallbackRankVods(candidates, vods, seen, perCategory, time.Now().Year()), nil
}

// buildRankRootVodsQuery 只查 vod_play_daily 里真有播放记录的片子，避免 LEFT JOIN 全表扫。
func buildRankRootVodsQuery(catIDs []int, perCategory, days int) (string, []any) {
	args := make([]any, 0, len(catIDs)+2)
	where := "v.deleted_at IS NULL AND v.status = 'published' AND v.category_id IN (" + placeholders(len(catIDs)) + ")"
	for _, cid := range catIDs {
		args = append(args, cid)
	}
	if clause, sinceArgs := heatSinceSQL("d.day", days); clause != "" {
		where += clause
		args = append(args, sinceArgs...)
	}
	args = append(args, perCategory)

	//nolint:gosec // 只拼常量片段与 placeholders，实际值全部走参数
	sqlText := `SELECT v.id, v.name, v.poster, v.remarks, v.score, SUM(d.plays) AS plays
FROM vod_play_daily d
JOIN vod v ON v.id = d.vod_id
WHERE ` + where + `
GROUP BY v.id, v.name, v.poster, v.remarks, v.score
HAVING plays > 0
ORDER BY plays DESC, v.id DESC LIMIT ?`
	return sqlText, args
}

// RecordPlay 把一次播放记到当天（榜单热度的唯一来源）。
func (r *VodRepo) RecordPlay(ctx context.Context, vodID int) error {
	if vodID <= 0 {
		return fmt.Errorf("mysql: vod_id 非法")
	}
	_, err := r.db.db.ExecContext(ctx, `INSERT INTO vod_play_daily (vod_id, day, plays)
VALUES (?, CURDATE(), 1)
ON DUPLICATE KEY UPDATE plays = plays + 1`, vodID)
	if err != nil {
		return fmt.Errorf("mysql: 记录播放失败: %w", err)
	}
	return nil
}
