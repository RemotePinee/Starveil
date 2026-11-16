package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// 客户端榜单：一条 SQL 出「分类 -> 影片」两层结构。

// RankGroupRow 是榜单里的一个分类分组。
type RankGroupRow struct {
	TypeID   int       `json:"vod_type_id"`
	TypeName string    `json:"vod_type_name"`
	Vods     []RankRow `json:"vod_list"`
}

// RankCatalog 返回按分类分组的榜单：每个分类下取点击量前 perCategory 部。
//
// 一条 SQL 完成，不用「分类列表 + 每类查一次」的 N+1：
// ROW_NUMBER 在分类内排名，SUM(hits) 给出分类总点击量，外层按总点击量排序，
// Go 只负责把连续的行折成分组。窗口函数与 CTE 都要 MySQL 8（项目基线）。
//
// 上限写死在这里而不是信任调用方：categoryLimit ≤ 8（客户端榜单页是横向
// 标签条，再多也放不下，且每多一组就多 perCategory 部片的流量），
// perCategory ≤ 20（一屏卡片数）。
func (r *VodRepo) RankCatalog(
	ctx context.Context, categoryLimit, perCategory, days int,
) ([]RankGroupRow, error) {
	if categoryLimit <= 0 || categoryLimit > 8 {
		categoryLimit = 6
	}
	if perCategory <= 0 || perCategory > 20 {
		perCategory = 10
	}
	where, args := rankCatalogWhere(days)
	//nolint:gosec // where 由本函数按固定片段拼装，变量全部走参数
	sqlText := `WITH top_cat AS (
 SELECT v.category_id, SUM(v.hits) AS cat_hits FROM vod v
 WHERE ` + where + `
 GROUP BY v.category_id ORDER BY cat_hits DESC LIMIT ?),
ranked AS (
 SELECT v.category_id, COALESCE(c.name,'') AS cat_name, v.id, v.name, v.poster,
  v.remarks, v.hits, v.score, tc.cat_hits,
  ROW_NUMBER() OVER (PARTITION BY v.category_id ORDER BY v.hits DESC, v.id DESC) AS rn
 FROM vod v
 JOIN top_cat tc ON tc.category_id = v.category_id
 LEFT JOIN category c ON c.id = v.category_id
 WHERE ` + where + `
)
SELECT category_id, cat_name, id, name, poster, remarks, hits, score
FROM ranked WHERE rn <= ?
ORDER BY cat_hits DESC, category_id, rn`
	queryArgs := make([]any, 0, len(args)*2+2)
	queryArgs = append(queryArgs, args...)
	queryArgs = append(queryArgs, categoryLimit)
	queryArgs = append(queryArgs, args...)
	queryArgs = append(queryArgs, perCategory)
	rows, err := r.db.db.QueryContext(ctx, sqlText, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询分类榜失败: %w", err)
	}
	defer func() { _ = rows.Close() }()
	return scanRankGroups(rows, categoryLimit, perCategory)
}

// rankCatalogWhere 组装分类榜的影片筛选：只算「有分类、有点击量、已发布」的片。
//
// category_id = 0 的片没有分类名，客户端会把这类分组当「没文字的标签」丢掉，
// 留在 SQL 里只会白占 categoryLimit 的名额。
// days>0 时只统计该窗口内上映/更新的片，与 TopByHits 的口径保持一致。
func rankCatalogWhere(days int) (string, []any) {
	where := "v.deleted_at IS NULL AND v.status = 'published' AND v.hits > 0 AND v.category_id > 0"
	if days <= 0 {
		return where, nil
	}
	return where + " AND v.updated_at >= ?", []any{time.Now().AddDate(0, 0, -days)}
}

// scanRankGroups 把「分类总点击量 -> 分类 id -> 分类内名次」排好序的行折成分组。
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
			&it.Remarks, &it.Hits, &it.Score); err != nil {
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
