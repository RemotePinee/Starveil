package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// AdminVodRow 是后台片库列表的一行。
type AdminVodRow struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Category string `json:"category"`
	// Poster 给概览页「最近入库」用：那格是海报墙，没有封面就只剩一行字
	Poster    string  `json:"poster"`
	Remarks   string  `json:"remarks"`
	Year      string  `json:"year"`
	Area      string  `json:"area"`
	Score     float64 `json:"score"`
	Hits      int     `json:"hits"`
	Episodes  int     `json:"episodes"`
	Status    string  `json:"status"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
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
	countSQL := "SELECT COUNT(*) FROM vod v WHERE " + cond
	if err := r.db.db.QueryRowContext(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计片库失败: %w", err)
	}

	//nolint:gosec // cond 与排序均由白名单拼装，用户输入全部走参数
	listSQL := `SELECT v.id, v.name, COALESCE(c.name,''), COALESCE(v.poster,''), v.remarks, v.year, v.area,
 v.score, v.hits, (SELECT COUNT(*) FROM vod_episode e WHERE e.vod_id = v.id),
 v.status, v.created_at, v.updated_at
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
	return out, total, nil
}

// scanAdminVods 读取片库行（与查询分离，便于控制在行数阈值内）。
func scanAdminVods(rows *sql.Rows, limit int) ([]AdminVodRow, error) {
	out := make([]AdminVodRow, 0, limit)
	for rows.Next() {
		var v AdminVodRow
		var created, updated interface{ Format(string) string }
		if err := rows.Scan(&v.ID, &v.Name, &v.Category, &v.Poster, &v.Remarks, &v.Year, &v.Area,
			&v.Score, &v.Hits, &v.Episodes, &v.Status, &created, &updated); err != nil {
			return nil, fmt.Errorf("mysql: 扫描片库失败: %w", err)
		}
		v.CreatedAt = created.Format("2006-01-02 15:04")
		v.UpdatedAt = updated.Format("2006-01-02 15:04")
		out = append(out, v)
	}
	return out, rows.Err()
}
