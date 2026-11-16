package mysql

import (
	"context"
	"database/sql"
	"fmt"
)

// 直播域的后台读写：分组与直播源。
// 与专题分开文件：直播有"分组 → 源"两级结构，揉在一起会超行数上限。

// ListLiveGroups 返回全部分组。
func (r *AdminOpsRepo) ListLiveGroups(ctx context.Context) ([]LiveGroupRow, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT id, name, sort, status FROM live_group ORDER BY sort, id")
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询直播分组失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]LiveGroupRow, 0, 8)
	for rows.Next() {
		var g LiveGroupRow
		if err := rows.Scan(&g.ID, &g.Name, &g.Sort, &g.Status); err != nil {
			return nil, fmt.Errorf("mysql: 扫描直播分组失败: %w", err)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// SaveLiveGroup 新增或更新分组。
func (r *AdminOpsRepo) SaveLiveGroup(ctx context.Context, g LiveGroupRow) (int, error) {
	if g.ID == 0 {
		res, err := r.db.db.ExecContext(ctx,
			"INSERT INTO live_group (name, sort, status) VALUES (?,?,?)", g.Name, g.Sort, g.Status)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增直播分组失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE live_group SET name=?, sort=?, status=? WHERE id=?", g.Name, g.Sort, g.Status, g.ID); err != nil {
		return 0, fmt.Errorf("mysql: 更新直播分组失败: %w", err)
	}
	return g.ID, nil
}

// DeleteLiveGroup 删除分组；组内还有直播时拒绝删除，避免留下孤儿数据。
func (r *AdminOpsRepo) DeleteLiveGroup(ctx context.Context, id int) error {
	var n int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM live WHERE group_id=?", id).Scan(&n); err != nil {
		return fmt.Errorf("mysql: 统计分组内直播失败: %w", err)
	}
	if n > 0 {
		return fmt.Errorf("mysql: 分组内还有 %d 个直播，先移走再删", n)
	}
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM live_group WHERE id=?", id); err != nil {
		return fmt.Errorf("mysql: 删除直播分组失败: %w", err)
	}
	return nil
}

// ListLives 返回直播源。
//
// 后台表格不翻页，条数靠 LIMIT 兜底（见 limit.go）；要显式指定条数用 ListLivesLimit。
func (r *AdminOpsRepo) ListLives(ctx context.Context) ([]LiveRow, error) {
	return r.ListLivesLimit(ctx, adminListDefaultLimit)
}

// ListLivesLimit 同 ListLives，条数由调用方给（超过上限会被收敛）。
func (r *AdminOpsRepo) ListLivesLimit(ctx context.Context, limit int) ([]LiveRow, error) {
	const q = `SELECT id, group_id, name, cover, url, epg_url, sort, status
FROM live ORDER BY group_id, sort, id LIMIT ?`
	rows, err := r.db.db.QueryContext(ctx, q, adminListLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询直播失败: %w", err)
	}
	return scanRows(rows, scanLive)
}

// scanLive 把一行 live 映射成 LiveRow。
func scanLive(rows *sql.Rows) (LiveRow, error) {
	var l LiveRow
	if err := rows.Scan(&l.ID, &l.GroupID, &l.Name, &l.Cover, &l.URL,
		&l.EpgURL, &l.Sort, &l.Status); err != nil {
		return LiveRow{}, fmt.Errorf("mysql: 扫描直播失败: %w", err)
	}
	return l, nil
}

// SaveLive 新增或更新直播源。
func (r *AdminOpsRepo) SaveLive(ctx context.Context, l LiveRow) (int, error) {
	return upsertRow(ctx, r.db.db, l.ID, upsertSpec{
		noun: "直播",
		insertSQL: `INSERT INTO live
 (group_id, name, cover, url, epg_url, sort, status) VALUES (?,?,?,?,?,?,?)`,
		insertArgs: []any{l.GroupID, l.Name, l.Cover, l.URL, l.EpgURL, l.Sort, l.Status},
		updateSQL: `UPDATE live SET
 group_id=?, name=?, cover=?, url=?, epg_url=?, sort=?, status=? WHERE id=?`,
		updateArgs: []any{l.GroupID, l.Name, l.Cover, l.URL, l.EpgURL, l.Sort, l.Status, l.ID},
	})
}

// DeleteLive 删除直播源。
func (r *AdminOpsRepo) DeleteLive(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM live WHERE id=?", id); err != nil {
		return fmt.Errorf("mysql: 删除直播失败: %w", err)
	}
	return nil
}
