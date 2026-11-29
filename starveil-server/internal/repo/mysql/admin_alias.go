package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ErrNotAlias 表示该源绑定不是 duplicate 别名，不能走撤销别名流程。
var ErrNotAlias = errors.New("mysql: 该绑定不是同源别名")

// AliasRow 是同源重复别名在后台列表里的一行。
type AliasRow struct {
	ID              int64        `json:"id"`
	VodID           int          `json:"vod_id"`
	VodName         string       `json:"vod_name"`
	SourceSiteID    int          `json:"source_site_id"`
	SourceName      string       `json:"source_name"`
	SourceVodID     string       `json:"source_vod_id"`
	DuplicateOf     int64        `json:"duplicate_of"`
	Priority        int          `json:"priority"`
	SourceUpdatedAt sql.NullTime `json:"source_updated_at"`
}

// ListAliases 返回同源别名列表（按主作品或采集源过滤），并给出总数。
func (r *AdminOpsRepo) ListAliases(ctx context.Context, primaryVodID, sourceID, limit, offset int) ([]AliasRow, int, error) {
	where := "s.status = 'duplicate'"
	args := make([]any, 0, 4)
	if primaryVodID > 0 {
		where += " AND s.vod_id = ?"
		args = append(args, primaryVodID)
	}
	if sourceID > 0 {
		where += " AND s.source_site_id = ?"
		args = append(args, sourceID)
	}
	var total int
	//nolint:gosec // where 仅由本函数的常量片段拼成，值全部走参数
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM vod_source s WHERE "+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("mysql: 统计别名失败: %w", err)
	}
	//nolint:gosec // 同上
	rows, err := r.db.db.QueryContext(ctx, `SELECT s.id, s.vod_id, v.name, s.source_site_id,
 COALESCE(cs.name, ''), s.source_vod_id, COALESCE(s.duplicate_of, 0), s.priority, s.source_updated_at
 FROM vod_source s
 JOIN vod v ON v.id = s.vod_id AND v.deleted_at IS NULL
 LEFT JOIN collect_source cs ON cs.id = s.source_site_id
 WHERE `+where+` ORDER BY s.id DESC LIMIT ? OFFSET ?`,
		append(args, limit, offset)...)
	if err != nil {
		return nil, 0, fmt.Errorf("mysql: 查询别名失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]AliasRow, 0, limit)
	for rows.Next() {
		var a AliasRow
		if err := rows.Scan(&a.ID, &a.VodID, &a.VodName, &a.SourceSiteID, &a.SourceName,
			&a.SourceVodID, &a.DuplicateOf, &a.Priority, &a.SourceUpdatedAt); err != nil {
			return nil, 0, fmt.Errorf("mysql: 扫描别名失败: %w", err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("mysql: 遍历别名失败: %w", err)
	}
	return out, total, nil
}

// UndoAlias 撤销一条同源别名。
//
// mode=promote：把别名改回 active，仍挂在当前作品下（误判为别名、其实同一部片）。
// mode=new_vod：以当前作品字段复制出一条 draft 新作品，把绑定迁过去并置 active。
// 两种模式都要等下一轮采集才会补剧集/元数据——采集是按源分类翻页的，没有单条目任务。
func (r *AdminOpsRepo) UndoAlias(ctx context.Context, sourceSiteID int, sourceVodID, mode string) (int, error) {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mysql: 开启撤销别名事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var (
		aliasID int64
		vodID   int
		status  string
	)
	err = tx.QueryRowContext(ctx, `SELECT id, vod_id, status FROM vod_source
 WHERE source_site_id = ? AND source_vod_id = ? FOR UPDATE`,
		sourceSiteID, sourceVodID).Scan(&aliasID, &vodID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取别名失败: %w", err)
	}
	if status != "duplicate" {
		return 0, ErrNotAlias
	}
	if mode == "promote" {
		return promoteAlias(ctx, tx, aliasID, vodID)
	}
	return splitAlias(ctx, tx, aliasID, vodID, sourceSiteID, sourceVodID)
}

// promoteAlias 把别名改回原作品下的 active 绑定。
func promoteAlias(ctx context.Context, tx *sql.Tx, aliasID int64, vodID int) (int, error) {
	if _, err := tx.ExecContext(ctx, `UPDATE vod_source
 SET status = 'active', duplicate_of = NULL, priority = 100 WHERE id = ?`, aliasID); err != nil {
		return 0, fmt.Errorf("mysql: 撤销别名失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("mysql: 提交撤销别名失败: %w", err)
	}
	return vodID, nil
}

// splitAlias 复制成 draft 新作品并把绑定迁过去。
func splitAlias(ctx context.Context, tx *sql.Tx, aliasID int64, vodID, sourceSiteID int, sourceVodID string) (int, error) {
	newID, err := cloneVodForAlias(ctx, tx, vodID, sourceSiteID, sourceVodID)
	if err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE vod_source
 SET vod_id = ?, status = 'active', duplicate_of = NULL, priority = 0 WHERE id = ?`, newID, aliasID); err != nil {
		return 0, fmt.Errorf("mysql: 迁移别名绑定失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("mysql: 提交撤销别名失败: %w", err)
	}
	return newID, nil
}

// cloneVodForAlias 复制当前作品字段生成 draft 新作品（等下一轮采集补内容）。
//
// 统计与正文不复制：hits/score/content 属于旧作品，draft 挂着一份旧数据会让后台
// 误以为新片已有热度与简介。海报/分类/演职员沿用，便于运营一眼认出是哪部。
func cloneVodForAlias(ctx context.Context, tx *sql.Tx, vodID, sourceSiteID int, sourceVodID string) (int, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO vod
 (name, sub_name, category_id, class, lang, year, area, actor, director, blurb,
  remarks, poster, backdrop, score, content, hits, is_finished, published_at, source_updated_at,
  area_list, year_list, class_list, lang_list,
  status, source_site_id, source_vod_id)
 SELECT name, sub_name, category_id, class, lang, year, area, actor, director, blurb,
  remarks, poster, backdrop, 0, '', 0, is_finished, published_at, source_updated_at,
  area_list, year_list, class_list, lang_list,
  'draft', ?, ?
 FROM vod WHERE id = ?`, sourceSiteID, sourceVodID, vodID)
	if err != nil {
		return 0, fmt.Errorf("mysql: 复制作品失败: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取新作品 id 失败: %w", err)
	}
	return int(id), nil
}
