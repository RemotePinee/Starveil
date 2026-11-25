package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
)

// 客户端榜单：热度 = **时间窗内的播放次数**（`vod_play_daily` 按天累计求和）。
//
// 不再读 `vod.hits`：那是采集带来的累计值，没有时间维度，日/周/月榜无法区分，
// 而且客户端从来没上报过点击，永远是 0。榜单的语义就是"这段时间谁被看得多"。
//
// 兼容 MySQL 5.7 与 8.0：分类树展开与跨分类截断在 Go 侧或普通 GROUP BY / LIMIT 中完成，
// 不依赖 WITH RECURSIVE 与窗口函数。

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

// heatSinceSQL 把时间窗换成 SQL 片段，0 表示不限时间（总榜）。
//
// **日期一律由数据库算**（`CURDATE()`），不在 Go 侧格式化：
// 进程是 Asia/Shanghai、MySQL 会话是 UTC，我们在 Go 里算"今天"会差一天，
// 表现就是日榜永远为空、播放却记到了昨天。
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
FROM vod v
JOIN vod_play_daily d ON d.vod_id = v.id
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
//
// 只列有已发布影片的根分类，按窗口热度排序；没热度的分类排在后面、组内为空，
// 客户端显示空态——标签不会因为"这两天没人点"而消失。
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

func (r *VodRepo) rankCategoryTotals(ctx context.Context, days int) (map[int]int, error) {
	heatWhere := "1 = 1"
	var args []any
	if clause, sinceArgs := heatSinceSQL("d.day", days); clause != "" {
		heatWhere += clause
		args = append(args, sinceArgs...)
	}
	//nolint:gosec // 只拼常量时间窗片段，时间窗参数走占位符
	sqlText := `SELECT v.category_id, COALESCE(SUM(h.plays), 0) AS cat_plays
FROM vod v
LEFT JOIN (
 SELECT d.vod_id, SUM(d.plays) AS plays FROM vod_play_daily d
 WHERE ` + heatWhere + ` GROUP BY d.vod_id
) h ON h.vod_id = v.id
WHERE v.deleted_at IS NULL AND v.status = 'published'
GROUP BY v.category_id`
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询分类榜失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	totals := make(map[int]int, 32)
	for rows.Next() {
		var catID, plays int
		if err := rows.Scan(&catID, &plays); err != nil {
			return nil, fmt.Errorf("mysql: 扫描分类榜汇总失败: %w", err)
		}
		totals[catID] = plays
	}
	return totals, rows.Err()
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
	sqlText, args := buildRankRootVodsQuery(catIDs, perCategory, days)
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询分类榜失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	vods := make([]RankRow, 0, perCategory)
	for rows.Next() {
		var it RankRow
		if err := rows.Scan(&it.VodID, &it.Name, &it.Poster, &it.Remarks, &it.Hits); err != nil {
			return nil, fmt.Errorf("mysql: 扫描分类榜失败: %w", err)
		}
		vods = append(vods, it)
	}
	return vods, rows.Err()
}

func buildRankRootVodsQuery(catIDs []int, perCategory, days int) (string, []any) {
	args := make([]any, 0, len(catIDs)+2)
	joinCond := "d.vod_id = v.id"
	if clause, sinceArgs := heatSinceSQL("d.day", days); clause != "" {
		joinCond += clause
		args = append(args, sinceArgs...)
	}
	for _, cid := range catIDs {
		args = append(args, cid)
	}
	args = append(args, perCategory)

	//nolint:gosec // 只拼常量片段与 placeholders，实际值全部走参数
	sqlText := `SELECT v.id, v.name, v.poster, v.remarks, COALESCE(SUM(d.plays), 0) AS plays
FROM vod v
LEFT JOIN vod_play_daily d ON ` + joinCond + `
WHERE v.deleted_at IS NULL AND v.status = 'published'
  AND v.category_id IN (` + placeholders(len(catIDs)) + `)
GROUP BY v.id, v.name, v.poster, v.remarks
ORDER BY plays DESC, v.id DESC LIMIT ?`
	return sqlText, args
}

// RecordPlay 把一次播放记到当天（榜单热度的唯一来源）。
//
// 一天一行、按片累计：日/周/月榜都是对这张表求和，不需要定时清零，
// 也不会因为"重置任务没跑"让日榜变成总榜。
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
