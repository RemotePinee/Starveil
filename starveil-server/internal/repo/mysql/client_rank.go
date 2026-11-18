package mysql

import (
	"context"
	"database/sql"
	"fmt"
)

// 客户端榜单：热度 = **时间窗内的播放次数**（`vod_play_daily` 按天累计求和）。
//
// 不再读 `vod.hits`：那是采集带来的累计值，没有时间维度，日/周/月榜无法区分，
// 而且客户端从来没上报过点击，永远是 0。榜单的语义就是"这段时间谁被看得多"。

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

// treeCTE 把「分类 → 根分类」展开成一张映射表。
//
// 排行榜按**一级分类**分榜：榜单标签必须和首页/筛选页的分类一致（电影、剧集、动漫…），
// 而影片挂在末级分类上。之前直接按 vod.category_id 分组，结果标签是
// 「电影 · 动作」「剧集 · 剧情」，同名子分类还会重复出现——那不是榜单该有的分类。
const treeCTE = `WITH RECURSIVE tree AS (
 SELECT id, id AS root_id, name AS root_name FROM category WHERE parent_id = 0 OR parent_id IS NULL
 UNION ALL
 SELECT c.id, t.root_id, t.root_name FROM category c JOIN tree t ON c.parent_id = t.id)`

// TopByHeat 按播放热度取榜；categoryID=0 为全站榜，否则是**根分类 id**（含全部子分类）。
func (r *VodRepo) TopByHeat(ctx context.Context, categoryID, limit, offset, days int) ([]RankRow, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	heatWhere := "1 = 1"
	heatArgs := make([]any, 0, 1)
	if clause, sinceArgs := heatSinceSQL("d.day", days); clause != "" {
		heatWhere += clause
		heatArgs = append(heatArgs, sinceArgs...)
	}
	args := append([]any{}, heatArgs...)
	where := "v.deleted_at IS NULL AND v.status = 'published'"
	if categoryID > 0 {
		where += " AND t.root_id = ?"
		args = append(args, categoryID)
	}
	args = append(args, limit, offset)

	//nolint:gosec // 只拼固定片段，时间窗/分类/分页全部走参数
	sqlText := treeCTE + `, heat AS (
 SELECT d.vod_id, SUM(d.plays) AS plays FROM vod_play_daily d
 WHERE ` + heatWhere + ` GROUP BY d.vod_id)
SELECT v.id, v.name, v.poster, v.remarks, v.score, SUM(h.plays) AS heat
FROM vod v
JOIN tree t ON t.id = v.category_id
JOIN heat h ON h.vod_id = v.id
WHERE ` + where + `
GROUP BY v.id, v.name, v.poster, v.remarks, v.score
ORDER BY heat DESC, v.id DESC LIMIT ? OFFSET ?`
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询榜单失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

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
	heatWhere := "1 = 1"
	heatArgs := make([]any, 0, 1)
	if clause, sinceArgs := heatSinceSQL("d.day", days); clause != "" {
		heatWhere += clause
		heatArgs = append(heatArgs, sinceArgs...)
	}

	//nolint:gosec // 只拼固定片段，时间窗与上限走参数
	sqlText := treeCTE + `, heat AS (
 SELECT d.vod_id, SUM(d.plays) AS plays FROM vod_play_daily d
 WHERE ` + heatWhere + ` GROUP BY d.vod_id),
root_rows AS (
 SELECT t.root_id AS category_id, t.root_name AS cat_name, v.id, v.name, v.poster, v.remarks,
  COALESCE(h.plays, 0) AS plays
 FROM vod v
 JOIN tree t ON t.id = v.category_id
 LEFT JOIN heat h ON h.vod_id = v.id
 WHERE v.deleted_at IS NULL AND v.status = 'published'),
cat_totals AS (
 SELECT category_id, SUM(plays) AS cat_plays FROM root_rows GROUP BY category_id),
top_cat AS (
 SELECT category_id FROM cat_totals ORDER BY cat_plays DESC, category_id LIMIT ?),
ranked AS (
 SELECT r.category_id, r.cat_name, r.id, r.name, r.poster, r.remarks, r.plays, ct.cat_plays,
  ROW_NUMBER() OVER (PARTITION BY r.category_id ORDER BY r.plays DESC, r.id DESC) AS rn
 FROM root_rows r
 JOIN cat_totals ct ON ct.category_id = r.category_id
 JOIN top_cat tc ON tc.category_id = r.category_id)
SELECT category_id, cat_name, id, name, poster, remarks, plays
FROM ranked WHERE rn <= ?
ORDER BY cat_plays DESC, category_id, rn`

	args := append([]any{}, heatArgs...)
	args = append(args, categoryLimit, perCategory)
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询分类榜失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanRankGroups(rows, categoryLimit, perCategory)
}

// scanRankGroups 把「分类总热度 -> 分类 id -> 类内名次」排好序的行折成分组。
//
// 依赖 SQL 的 ORDER BY：同一分类的行必须连续，否则会折出两个同名分组。
func scanRankGroups(rows *sql.Rows, categoryLimit, perCategory int) ([]RankGroupRow, error) {
	out := make([]RankGroupRow, 0, categoryLimit)
	for rows.Next() {
		var (
			g  RankGroupRow
			it RankRow
		)
		if err := rows.Scan(&g.TypeID, &g.TypeName, &it.VodID, &it.Name, &it.Poster,
			&it.Remarks, &it.Hits); err != nil {
			return nil, fmt.Errorf("mysql: 扫描分类榜失败: %w", err)
		}
		if n := len(out); n > 0 && out[n-1].TypeID == g.TypeID {
			out[n-1].Vods = append(out[n-1].Vods, it)
			continue
		}
		g.Vods = make([]RankRow, 0, perCategory)
		g.Vods = append(g.Vods, it)
		out = append(out, g)
	}
	return out, rows.Err()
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
