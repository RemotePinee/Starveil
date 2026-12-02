package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// AdminVodRow 是后台片库列表的一行。
type AdminVodRow struct {
	ID         int    `json:"id"`
	Name       string `json:"name"`
	CategoryID int    `json:"category_id"`
	Category   string `json:"category"`
	// Poster 给概览页「最近入库」用：那格是海报墙，没有封面就只剩一行字
	Poster   string  `json:"poster"`
	Remarks  string  `json:"remarks"`
	Year     string  `json:"year"`
	Area     string  `json:"area"`
	Score    float64 `json:"score"`
	Hits     int     `json:"hits"`
	Episodes int     `json:"episodes"`
	// Sources 是 active 源绑定里的采集源个数（同源多线路不重复计数）。
	Sources   int    `json:"sources_count"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

// AdminVodFilter 是片库筛选条件。
type AdminVodFilter struct {
	Keyword    string
	CategoryID int
	Status     string
	// Sort 允许空 / "updated"（按最近修改）或 "created"（按首次入库时间倒序）。
	Sort  string
	Page  int
	Limit int
	// SkipTotal 为真时不执行 COUNT(*)，供概览「最近入库」等不需要总数的场景使用。
	SkipTotal bool
}

// adminVodOrder 把前端传入的 sort 收口到固定白名单，绝不拼进原始用户输入。
func adminVodOrder(sort string) string {
	switch sort {
	case "created":
		return "v.created_at DESC, v.id DESC"
	default:
		return "v.updated_at DESC, v.id DESC"
	}
}

// AdminListVods 分页查片库。
func (r *AdminOpsRepo) AdminListVods(ctx context.Context, f AdminVodFilter) ([]AdminVodRow, int, error) {
	where := []string{"v.deleted_at IS NULL"}
	args := make([]any, 0, 6)
	if f.Keyword != "" {
		// 中文 >=2 字走 ngram 全文索引，单字回退 LIKE（详见 vod_search.go）
		cond, arg := nameSearch("v", f.Keyword, wantFulltext(f.Keyword) && fulltextReady(ctx, r.db))
		where = append(where, cond)
		args = append(args, arg)
	}
	if f.CategoryID > 0 {
		where = append(where, "v.category_id = ?")
		args = append(args, f.CategoryID)
	}
	if f.Status != "" {
		where = append(where, "v.status = ?")
		args = append(args, f.Status)
	}
	cond := strings.Join(where, " AND ")

	var total int
	if !f.SkipTotal {
		countSQL := "SELECT COUNT(*) FROM vod v WHERE " + cond
		if err := r.db.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
			return nil, 0, fmt.Errorf("mysql: 统计片库失败: %w", err)
		}
	}

	//nolint:gosec // cond 与排序均由白名单拼装，用户输入全部走参数
	listSQL := `SELECT v.id, v.name, v.category_id, COALESCE(c.name,''), COALESCE(v.poster,''), v.remarks, v.year, v.area,
 v.score, v.hits, v.status, v.created_at, v.updated_at,
 (SELECT COUNT(DISTINCT s.source_site_id) FROM vod_source s WHERE s.vod_id = v.id AND s.status = 'active')
FROM vod v LEFT JOIN category c ON c.id = v.category_id
WHERE ` + cond + " ORDER BY " + adminVodOrder(f.Sort) + " LIMIT ? OFFSET ?"
	args = append(args, f.Limit, (f.Page-1)*f.Limit)

	rows, err := r.db.db.QueryContext(ctx, listSQL, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询片库失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out, err := scanAdminVods(rows, f.Limit)
	if err != nil {
		return nil, 0, err
	}
	if err := r.fillAdminVodEpisodes(ctx, out); err != nil {
		return nil, 0, err
	}
	return out, total, nil
}

// AdminCountVods 单独统计符合筛选条件的影片总数（供后台分页总条数缓存复用）。
func (r *AdminOpsRepo) AdminCountVods(ctx context.Context, categoryID int, status string) (int, error) {
	where := []string{"v.deleted_at IS NULL"}
	args := make([]any, 0, 2)
	if categoryID > 0 {
		where = append(where, "v.category_id = ?")
		args = append(args, categoryID)
	}
	if status != "" {
		where = append(where, "v.status = ?")
		args = append(args, status)
	}
	var total int
	//nolint:gosec // 条件全部为常量列与占位符
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM vod v WHERE "+strings.Join(where, " AND "), args...).Scan(&total); err != nil {
		return 0, fmt.Errorf("mysql: 统计片库失败: %w", err)
	}
	return total, nil
}

// fillAdminVodEpisodes 用单条 IN + GROUP BY 批量查本页影片的集数，替代 N 次相关子查询。
func (r *AdminOpsRepo) fillAdminVodEpisodes(ctx context.Context, list []AdminVodRow) error {
	if len(list) == 0 {
		return nil
	}
	args := make([]any, len(list))
	for i := range list {
		args[i] = list[i].ID
	}
	//nolint:gosec // placeholders 仅由长度生成，id 全部走参数
	// 一条片通常有多条线路，每条线路各有自己的集数；直接 COUNT(*) 会把线路数乘进集数，
	// 3 条线路各 40 集会显示成 120。取「单条线路的最大集数」才是运营理解的「更新到第几集」。
	q := "SELECT vod_id, MAX(cnt) FROM (SELECT vod_id, source_index, COUNT(*) AS cnt" +
		" FROM vod_episode WHERE vod_id IN (" + placeholders(len(list)) +
		") GROUP BY vod_id, source_index) t GROUP BY vod_id"
	rows, err := r.db.db.QueryContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("mysql: 批量统计剧集数失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	counts := make(map[int]int, len(list))
	for rows.Next() {
		var vodID, n int
		if err := rows.Scan(&vodID, &n); err != nil {
			return fmt.Errorf("mysql: 扫描剧集统计失败: %w", err)
		}
		counts[vodID] = n
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range list {
		list[i].Episodes = counts[list[i].ID]
	}
	return nil
}

// scanAdminVods 读取片库行（与查询分离，便于控制在行数阈值内）。
func scanAdminVods(rows *sql.Rows, limit int) ([]AdminVodRow, error) {
	out := make([]AdminVodRow, 0, limit)
	for rows.Next() {
		var v AdminVodRow
		var created, updated interface{ Format(string) string }
		if err := rows.Scan(&v.ID, &v.Name, &v.CategoryID, &v.Category, &v.Poster, &v.Remarks, &v.Year, &v.Area,
			&v.Score, &v.Hits, &v.Status, &created, &updated, &v.Sources); err != nil {
			return nil, fmt.Errorf("mysql: 扫描片库失败: %w", err)
		}
		v.CreatedAt = created.Format("2006-01-02 15:04")
		v.UpdatedAt = updated.Format("2006-01-02 15:04")
		out = append(out, v)
	}
	return out, rows.Err()
}
