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

// AdminListCategories 返回分类（带影片数）。
//
// 后台表格不翻页，条数靠 LIMIT 兜底（见 limit.go）。分类被后台的父级下拉框复用，
// 条数超过默认值时会缺项——这是有意的兑换：无上限的全表返回在脏数据下会把后台拖死，
// 需要全量时由调用方显式走 AdminListCategoriesLimit。
func (r *AdminOpsRepo) AdminListCategories(ctx context.Context) ([]CategoryRow, error) {
	return r.AdminListCategoriesLimit(ctx, adminListDefaultLimit)
}

// AdminListCategoriesLimit 同 AdminListCategories，条数由调用方给（超过上限会被收敛）。
//
//nolint:dupl // 与其它列表 scan 同形，抽泛型会让列映射更难核对
func (r *AdminOpsRepo) AdminListCategoriesLimit(ctx context.Context, limit int) ([]CategoryRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT c.id, c.parent_id, c.name, c.sort,
 COALESCE(c.source_type_id,''), (SELECT COUNT(*) FROM vod v WHERE v.category_id = c.id AND v.deleted_at IS NULL)
FROM category c ORDER BY c.sort, c.id LIMIT ?`, adminListLimit(limit))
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
func (r *AdminOpsRepo) AdminSaveGroup(ctx context.Context, g GroupAdminRow) (int, error) {
	return upsertRow(ctx, r.db.db, g.ID, upsertSpec{
		noun: "会员组",
		insertSQL: `INSERT INTO account_group
 (name, status, sort, points_daily, points_week, points_month, points_year) VALUES (?,?,?,?,?,?,?)`,
		insertArgs: []any{g.Name, g.Status, g.Sort, g.PointsDay, g.PointsWeek, g.PointsMonth, g.PointsYear},
		updateSQL: `UPDATE account_group SET name=?, status=?, sort=?,
 points_daily=?, points_week=?, points_month=?, points_year=? WHERE id=?`,
		updateArgs: []any{g.Name, g.Status, g.Sort, g.PointsDay, g.PointsWeek,
			g.PointsMonth, g.PointsYear, g.ID},
	})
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

// AdminListDanmaku 分页查弹幕审核队列，返回当页数据与筛选后的总数。
//
// count 与 list 是两条独立 SQL：总数不能靠「本页返回了几条」反推，
// 也不能把 list 语句删列当 count 用——JOIN 与 ORDER BY 都不同，改错只会静默算错。
func (r *AdminOpsRepo) AdminListDanmaku(
	ctx context.Context, vodID, status, page, limit int,
) ([]DanmakuAdminRow, int, error) {
	where, args := danmakuWhere(vodID, status)
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM danmaku d WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计弹幕失败: %w", err)
	}

	//nolint:gosec // where 由本包按固定片段拼装，用户输入全部走参数
	listSQL := `SELECT d.danmaku_id, d.vod_id, COALESCE(v.name,''), d.vod_nid,
 d.danmaku_text, d.danmaku_time, d.danmaku_status, d.user_name
FROM danmaku d LEFT JOIN vod v ON v.id = d.vod_id
WHERE ` + where + " ORDER BY d.danmaku_id DESC LIMIT ? OFFSET ?"
	listArgs := append(append([]any{}, args...), limit, (page-1)*limit)
	rows, err := r.db.db.QueryContext(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询弹幕失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]DanmakuAdminRow, 0, limit)
	for rows.Next() {
		var d DanmakuAdminRow
		var at float64
		if err := rows.Scan(&d.ID, &d.VodID, &d.VodName, &d.Ep, &d.Text, &at, &d.Status, &d.User); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描弹幕失败: %w", err)
		}
		d.At = int(at)
		out = append(out, d)
	}
	return out, total, rows.Err()
}

// danmakuWhere 组装审核筛选条件：vod_id 缺省时不过滤，status 只在 0/1 时生效（-1 表示全部）。
//
// 抽出来是为了让 count 与 list 用**同一份**条件：两处各写一遍，
// 迟早出现「列表有 30 条，总数说有 0 条」。
func danmakuWhere(vodID, status int) (string, []any) {
	where := "1=1"
	args := make([]any, 0, 2)
	if vodID > 0 {
		where += " AND d.vod_id = ?"
		args = append(args, vodID)
	}
	if status >= 0 && status <= 1 {
		where += " AND d.danmaku_status = ?"
		args = append(args, status)
	}
	return where, args
}

// statusBatch 描述"把一张表的若干行改成同一个状态"。
//
// 表名、主键列、状态列只由本包传常量，ids 一律走占位符（placeholders），
// 不接受任何来自请求的标识符。
type statusBatch struct {
	Table  string
	IDCol  string
	SetCol string
	Status any
}

// updateStatusBatch 用一条 UPDATE ... IN 改多行，返回实际改动行数。
//
// "批量在一个事务里"由这条语句本身满足：InnoDB 的单条 UPDATE 要么全成要么全不成，
// 再套一层 BeginTx 只是多一次往返；真正会留下半套状态的是"循环单条更新"。
// ids 的去重与条数上限由 service 层决定（这层不做隐藏的业务判断）。
func (r *AdminOpsRepo) updateStatusBatch(ctx context.Context, b statusBatch, ids []int64) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	args := make([]any, 0, len(ids)+1)
	args = append(args, b.Status)
	for _, id := range ids {
		args = append(args, id)
	}
	// 表名与列名只来自本包的 statusBatch 常量（不接受请求参数），ids 全部走占位符。
	//nolint:gosec // G202 的拼接在 grep 得到的表名上，见上一行
	res, err := r.db.db.ExecContext(ctx,
		"UPDATE "+b.Table+" SET "+b.SetCol+" = ? WHERE "+b.IDCol+" IN ("+placeholders(len(ids))+")", args...)
	if err != nil {
		return 0, fmt.Errorf("mysql: 批量更新 %s 状态失败: %w", b.Table, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取改动行数失败: %w", err)
	}
	return int(n), nil
}

// AdminSetDanmakuStatus 审核单条弹幕（1 通过 / 0 屏蔽），返回实际改动行数。
//
// 单条就是"长度为 1 的批量"：与 AdminSetDanmakuStatusBatch 共用同一条 UPDATE，
// 两套 SQL 分开写迟早出现"单条能改、批量改不动"这种勾了第二条才发现的分裂。
func (r *AdminOpsRepo) AdminSetDanmakuStatus(ctx context.Context, id int64, status int) (int, error) {
	return r.AdminSetDanmakuStatusBatch(ctx, []int64{id}, status)
}

// AdminSetDanmakuStatusBatch 批量审核弹幕（1 通过 / 0 屏蔽），返回实际改动行数。
func (r *AdminOpsRepo) AdminSetDanmakuStatusBatch(ctx context.Context, ids []int64, status int) (int, error) {
	return r.updateStatusBatch(ctx, statusBatch{
		Table: "danmaku", IDCol: "danmaku_id", SetCol: "danmaku_status", Status: status,
	}, ids)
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

// AdminListComments 分页查评论审核队列，返回当页数据与筛选后的总数。
//
//nolint:dupl // 与留言审核同形；抽泛型会把两张表不同的列映射藏进回调，更难核对
func (r *AdminOpsRepo) AdminListComments(
	ctx context.Context, status string, page, limit int,
) ([]CommentAdminRow, int, error) {
	where, args := statusWhere("c.status", status)
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM comment c WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计评论失败: %w", err)
	}

	//nolint:gosec // where 由本包按固定片段拼装，用户输入全部走参数
	listSQL := `SELECT c.id, c.vod_id, COALESCE(v.name,''),
 COALESCE(NULLIF(c.user_name,''), a.username, ''), c.content, c.status, c.created_at
FROM comment c LEFT JOIN vod v ON v.id = c.vod_id LEFT JOIN account a ON a.id = c.account_id
WHERE ` + where + " ORDER BY c.id DESC LIMIT ? OFFSET ?"
	listArgs := append(append([]any{}, args...), limit, (page-1)*limit)
	rows, err := r.db.db.QueryContext(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询评论失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CommentAdminRow, 0, limit)
	for rows.Next() {
		var c CommentAdminRow
		var at interface{ Format(string) string }
		if err := rows.Scan(&c.ID, &c.VodID, &c.VodName, &c.User, &c.Content, &c.Status, &at); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描评论失败: %w", err)
		}
		c.At = at.Format("2006-01-02 15:04")
		out = append(out, c)
	}
	return out, total, rows.Err()
}

// statusWhere 组装「可选状态过滤」：status 为空表示不筛。
//
// column 只由本包传常量，不接受请求参数（用户的 status 走 ? 占位）。
func statusWhere(column, status string) (string, []any) {
	if status == "" {
		return "1=1", nil
	}
	return "1=1 AND " + column + " = ?", []any{status}
}

// AdminSetCommentStatus 审核单条评论，返回实际改动行数（口径见 AdminSetDanmakuStatus）。
func (r *AdminOpsRepo) AdminSetCommentStatus(ctx context.Context, id int64, status string) (int, error) {
	return r.AdminSetCommentStatusBatch(ctx, []int64{id}, status)
}

// AdminSetCommentStatusBatch 批量审核评论，返回实际改动行数。
func (r *AdminOpsRepo) AdminSetCommentStatusBatch(ctx context.Context, ids []int64, status string) (int, error) {
	return r.updateStatusBatch(ctx, statusBatch{
		Table: "comment", IDCol: "id", SetCol: "status", Status: status,
	}, ids)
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

// AdminListGbook 分页查留言审核队列，返回当页数据与筛选后的总数。
//
//nolint:dupl // 与评论审核同形，见 AdminListComments 的说明
func (r *AdminOpsRepo) AdminListGbook(
	ctx context.Context, status string, page, limit int,
) ([]GbookAdminRow, int, error) {
	where, args := statusWhere("g.status", status)
	var total int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM gbook g WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计留言失败: %w", err)
	}

	//nolint:gosec // where 由本包按固定片段拼装，用户输入全部走参数
	listSQL := `SELECT g.id, COALESCE(a.username,''), g.content, g.status, g.created_at
FROM gbook g LEFT JOIN account a ON a.id = g.account_id WHERE ` + where +
		" ORDER BY g.id DESC LIMIT ? OFFSET ?"
	listArgs := append(append([]any{}, args...), limit, (page-1)*limit)
	rows, err := r.db.db.QueryContext(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询留言失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]GbookAdminRow, 0, limit)
	for rows.Next() {
		var g GbookAdminRow
		var at interface{ Format(string) string }
		if err := rows.Scan(&g.ID, &g.User, &g.Content, &g.Status, &at); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描留言失败: %w", err)
		}
		g.At = at.Format("2006-01-02 15:04")
		out = append(out, g)
	}
	return out, total, rows.Err()
}

// AdminSetGbookStatus 审核单条留言，返回实际改动行数（口径见 AdminSetDanmakuStatus）。
func (r *AdminOpsRepo) AdminSetGbookStatus(ctx context.Context, id int64, status string) (int, error) {
	return r.AdminSetGbookStatusBatch(ctx, []int64{id}, status)
}

// AdminSetGbookStatusBatch 批量审核留言，返回实际改动行数。
func (r *AdminOpsRepo) AdminSetGbookStatusBatch(ctx context.Context, ids []int64, status string) (int, error) {
	return r.updateStatusBatch(ctx, statusBatch{
		Table: "gbook", IDCol: "id", SetCol: "status", Status: status,
	}, ids)
}

// AdminDeleteGbook 删除留言。
func (r *AdminOpsRepo) AdminDeleteGbook(ctx context.Context, id int64) error {
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM gbook WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除留言失败: %w", err)
	}
	return nil
}
