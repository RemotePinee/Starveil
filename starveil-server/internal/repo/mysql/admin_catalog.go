package mysql

import (
	"context"
	"fmt"
	"strings"
)

// 后台目录类数据：分类、会员组、弹幕、评论/留言审核。

// CategoryRow 是后台分类行。
type CategoryRow struct {
	ID       int    `json:"id"`
	ParentID int    `json:"parent_id"`
	Name     string `json:"name"`
	Sort     int    `json:"sort"`
	SourceID string `json:"source_type_id"`
	Count    int    `json:"vod_count"`
}

// AdminListCategories 返回全部分类（带影片数）。
//
//nolint:dupl // 与其它列表 scan 同形，抽泛型会让列映射更难核对
func (r *AdminOpsRepo) AdminListCategories(ctx context.Context) ([]CategoryRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT c.id, c.parent_id, c.name, c.sort,
 COALESCE(c.source_type_id,''), (SELECT COUNT(*) FROM vod v WHERE v.category_id = c.id AND v.deleted_at IS NULL)
FROM category c ORDER BY c.sort, c.id`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询分类失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CategoryRow, 0, 32)
	for rows.Next() {
		var c CategoryRow
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Name, &c.Sort, &c.SourceID, &c.Count); err != nil {
			return nil, fmt.Errorf("mysql: 扫描分类失败: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AdminSaveCategory 新增或更新分类。
func (r *AdminOpsRepo) AdminSaveCategory(ctx context.Context, c CategoryRow) (int, error) {
	sourceID := strings.TrimSpace(c.SourceID)
	if c.ID == 0 {
		res, err := r.db.db.ExecContext(ctx,
			"INSERT INTO category (parent_id, name, sort, source_type_id) VALUES (?,?,?,?)",
			c.ParentID, c.Name, c.Sort, nullableString(sourceID))
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增分类失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE category SET parent_id=?, name=?, sort=?, source_type_id=? WHERE id=?",
		c.ParentID, c.Name, c.Sort, nullableString(sourceID), c.ID); err != nil {
		return 0, fmt.Errorf("mysql: 更新分类失败: %w", err)
	}
	return c.ID, nil
}

// AdminDeleteCategory 删除分类；分类下还有影片时拒绝。
func (r *AdminOpsRepo) AdminDeleteCategory(ctx context.Context, id int) error {
	var n int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM vod WHERE category_id = ? AND deleted_at IS NULL", id).Scan(&n); err != nil {
		return fmt.Errorf("mysql: 统计分类影片失败: %w", err)
	}
	if n > 0 {
		return fmt.Errorf("mysql: 分类下还有 %d 部影片，先移走再删", n)
	}
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM category WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除分类失败: %w", err)
	}
	return nil
}

// GroupAdminRow 是后台会员组行（含 mac_group 的积分梯度）。
type GroupAdminRow struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Status      string `json:"status"`
	Sort        int    `json:"sort"`
	PointsDay   int    `json:"points_daily"`
	PointsWeek  int    `json:"points_week"`
	PointsMonth int    `json:"points_month"`
	PointsYear  int    `json:"points_year"`
	Popedom     string `json:"popedom"`
}

// AdminListGroups 返回会员组。
//
//nolint:dupl // 与其它列表的 scan 循环同形，抽象成泛型反而让列映射更难核对
func (r *AdminOpsRepo) AdminListGroups(ctx context.Context) ([]GroupAdminRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, name, status, sort, points_daily,
 points_week, points_month, points_year, COALESCE(CAST(popedom AS CHAR),'')
FROM account_group ORDER BY sort, id`)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询会员组失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]GroupAdminRow, 0, 8)
	for rows.Next() {
		var g GroupAdminRow
		if err := rows.Scan(&g.ID, &g.Name, &g.Status, &g.Sort, &g.PointsDay,
			&g.PointsWeek, &g.PointsMonth, &g.PointsYear, &g.Popedom); err != nil {
			return nil, fmt.Errorf("mysql: 扫描会员组失败: %w", err)
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// AdminSaveGroup 新增或更新会员组。
//
//nolint:dupl // 与其它 upsert 同形；拆开会把 SQL 打散到多处
func (r *AdminOpsRepo) AdminSaveGroup(ctx context.Context, g GroupAdminRow) (int, error) {
	if g.ID == 0 {
		res, err := r.db.db.ExecContext(ctx, `INSERT INTO account_group
 (name, status, sort, points_daily, points_week, points_month, points_year) VALUES (?,?,?,?,?,?,?)`,
			g.Name, g.Status, g.Sort, g.PointsDay, g.PointsWeek, g.PointsMonth, g.PointsYear)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增会员组失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE account_group SET name=?, status=?, sort=?,
 points_daily=?, points_week=?, points_month=?, points_year=? WHERE id=?`,
		g.Name, g.Status, g.Sort, g.PointsDay, g.PointsWeek, g.PointsMonth, g.PointsYear, g.ID); err != nil {
		return 0, fmt.Errorf("mysql: 更新会员组失败: %w", err)
	}
	return g.ID, nil
}

// AdminDeleteGroup 删除会员组（被账号引用时拒绝）。
func (r *AdminOpsRepo) AdminDeleteGroup(ctx context.Context, id int) error {
	var n int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM account WHERE group_id = ? AND deleted_at IS NULL", id).Scan(&n); err != nil {
		return fmt.Errorf("mysql: 统计组内账号失败: %w", err)
	}
	if n > 0 {
		return fmt.Errorf("mysql: 还有 %d 个账号属于该组", n)
	}
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM account_group WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除会员组失败: %w", err)
	}
	return nil
}

// DanmakuAdminRow 是后台弹幕行。
type DanmakuAdminRow struct {
	ID      int    `json:"id"`
	VodID   int    `json:"vod_id"`
	VodName string `json:"vod_name"`
	Ep      int    `json:"episode"`
	Text    string `json:"text"`
	At      int    `json:"at"`
	Status  int    `json:"status"`
	User    string `json:"user_name"`
}

// AdminListDanmaku 按影片/集/状态筛选弹幕。
func (r *AdminOpsRepo) AdminListDanmaku(ctx context.Context, vodID, status int) ([]DanmakuAdminRow, error) {
	args := make([]any, 0, 2)
	where := "1=1"
	if vodID > 0 {
		where += " AND d.vod_id = ?"
		args = append(args, vodID)
	}
	if status >= 0 && status <= 1 {
		where += " AND d.danmaku_status = ?"
		args = append(args, status)
	}
	rows, err := r.db.db.QueryContext(ctx, `SELECT d.danmaku_id, d.vod_id, COALESCE(v.name,''), d.vod_nid,
 d.danmaku_text, d.danmaku_time, d.danmaku_status, d.user_name
FROM danmaku d LEFT JOIN vod v ON v.id = d.vod_id
WHERE `+where+" ORDER BY d.danmaku_id DESC LIMIT 200", args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询弹幕失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]DanmakuAdminRow, 0, 50)
	for rows.Next() {
		var d DanmakuAdminRow
		var at float64
		if err := rows.Scan(&d.ID, &d.VodID, &d.VodName, &d.Ep, &d.Text, &at, &d.Status, &d.User); err != nil {
			return nil, fmt.Errorf("mysql: 扫描弹幕失败: %w", err)
		}
		d.At = int(at)
		out = append(out, d)
	}
	return out, rows.Err()
}

// AdminSetDanmakuStatus 审核弹幕（1 通过 / 0 屏蔽）。
func (r *AdminOpsRepo) AdminSetDanmakuStatus(ctx context.Context, id, status int) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE danmaku SET danmaku_status = ? WHERE danmaku_id = ?", status, id); err != nil {
		return fmt.Errorf("mysql: 更新弹幕状态失败: %w", err)
	}
	return nil
}

// AdminDeleteDanmaku 删除弹幕。
func (r *AdminOpsRepo) AdminDeleteDanmaku(ctx context.Context, id int) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM danmaku WHERE danmaku_id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除弹幕失败: %w", err)
	}
	return nil
}

// CommentAdminRow 是后台评论行。
type CommentAdminRow struct {
	ID      int64  `json:"id"`
	VodID   int    `json:"vod_id"`
	VodName string `json:"vod_name"`
	User    string `json:"user_name"`
	Content string `json:"content"`
	Status  string `json:"status"`
	At      string `json:"created_at"`
}

// AdminListComments 审核列表（可按状态过滤）。
func (r *AdminOpsRepo) AdminListComments(ctx context.Context, status string, limit int) ([]CommentAdminRow, error) {
	args := make([]any, 0, 2)
	where := "1=1"
	if status != "" {
		where += " AND c.status = ?"
		args = append(args, status)
	}
	args = append(args, limit)
	rows, err := r.db.db.QueryContext(ctx, `SELECT c.id, c.vod_id, COALESCE(v.name,''),
 COALESCE(NULLIF(c.user_name,''), a.username, ''), c.content, c.status, c.created_at
FROM comment c LEFT JOIN vod v ON v.id = c.vod_id LEFT JOIN account a ON a.id = c.account_id
WHERE `+where+" ORDER BY c.id DESC LIMIT ?", args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询评论失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CommentAdminRow, 0, limit)
	for rows.Next() {
		var c CommentAdminRow
		var at interface{ Format(string) string }
		if err := rows.Scan(&c.ID, &c.VodID, &c.VodName, &c.User, &c.Content, &c.Status, &at); err != nil {
			return nil, fmt.Errorf("mysql: 扫描评论失败: %w", err)
		}
		c.At = at.Format("2006-01-02 15:04")
		out = append(out, c)
	}
	return out, rows.Err()
}

// AdminSetCommentStatus 审核评论。
func (r *AdminOpsRepo) AdminSetCommentStatus(ctx context.Context, id int64, status string) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE comment SET status = ? WHERE id = ?", status, id); err != nil {
		return fmt.Errorf("mysql: 更新评论状态失败: %w", err)
	}
	return nil
}

// AdminDeleteComment 删除评论。
func (r *AdminOpsRepo) AdminDeleteComment(ctx context.Context, id int64) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM comment WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除评论失败: %w", err)
	}
	return nil
}

func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// GbookAdminRow 是后台留言行。
type GbookAdminRow struct {
	ID      int64  `json:"id"`
	User    string `json:"user_name"`
	Content string `json:"content"`
	Status  string `json:"status"`
	At      string `json:"created_at"`
}

// AdminListGbook 留言审核列表。
func (r *AdminOpsRepo) AdminListGbook(ctx context.Context, status string, limit int) ([]GbookAdminRow, error) {
	args := make([]any, 0, 2)
	where := "1=1"
	if status != "" {
		where += " AND g.status = ?"
		args = append(args, status)
	}
	args = append(args, limit)
	rows, err := r.db.db.QueryContext(ctx, `SELECT g.id, COALESCE(a.username,''), g.content, g.status, g.created_at
FROM gbook g LEFT JOIN account a ON a.id = g.account_id WHERE `+where+" ORDER BY g.id DESC LIMIT ?", args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询留言失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]GbookAdminRow, 0, limit)
	for rows.Next() {
		var g GbookAdminRow
		var at interface{ Format(string) string }
		if err := rows.Scan(&g.ID, &g.User, &g.Content, &g.Status, &at); err != nil {
			return nil, fmt.Errorf("mysql: 扫描留言失败: %w", err)
		}
		g.At = at.Format("2006-01-02 15:04")
		out = append(out, g)
	}
	return out, rows.Err()
}

// AdminSetGbookStatus 审核留言。
func (r *AdminOpsRepo) AdminSetGbookStatus(ctx context.Context, id int64, status string) error {
	if _, err := r.db.db.ExecContext(ctx, "UPDATE gbook SET status = ? WHERE id = ?", status, id); err != nil {
		return fmt.Errorf("mysql: 更新留言状态失败: %w", err)
	}
	return nil
}

// AdminDeleteGbook 删除留言。
func (r *AdminOpsRepo) AdminDeleteGbook(ctx context.Context, id int64) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM gbook WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除留言失败: %w", err)
	}
	return nil
}
