package mysql

import (
	"context"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// 后台分类读写与四维筛选词编解码（与弹幕/评论/留言分离，保持文件内聚）。

// CategoryRow 是后台分类行。
type CategoryRow struct {
	ID       int    `json:"id"`
	ParentID int    `json:"parent_id"`
	Name     string `json:"name"`
	Sort     int    `json:"sort"`
	SourceID string `json:"source_type_id"`
	Count    int    `json:"vod_count"`

	// 四维筛选词：给人看的逗号串（如 "内地,韩国"），
	// 库里存的是 extend_filter 的 JSON，转换只在本文件发生——
	// 前端不解析 JSON，后台表单也不会因为格式写错而存进脏数据。
	ExtendArea  string `json:"extend_area"`
	ExtendYear  string `json:"extend_year"`
	ExtendClass string `json:"extend_class"`
	ExtendLang  string `json:"extend_lang"`
}

// AdminListCategories 返回分类（带影片数）。
func (r *AdminOpsRepo) AdminListCategories(ctx context.Context) ([]CategoryRow, error) {
	return r.AdminListCategoriesLimit(ctx, adminListDefaultLimit)
}

// AdminListCategoriesLimit 同 AdminListCategories，条数由调用方给（超过上限会被收敛）。
//
//nolint:dupl // 与其它列表 scan 同形，抽泛型会让列映射更难核对
func (r *AdminOpsRepo) AdminListCategoriesLimit(ctx context.Context, limit int) ([]CategoryRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT c.id, c.parent_id, c.name, c.sort,
 COALESCE(c.source_type_id,''), COALESCE(c.extend_filter,''),
 (SELECT COUNT(*) FROM vod v WHERE v.category_id = c.id AND v.deleted_at IS NULL)
FROM category c ORDER BY c.sort, c.id LIMIT ?`, adminListLimit(limit))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询分类失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CategoryRow, 0, 32)
	for rows.Next() {
		var c CategoryRow
		var extendRaw string
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Name, &c.Sort, &c.SourceID, &extendRaw, &c.Count); err != nil {
			return nil, fmt.Errorf("mysql: 扫描分类失败: %w", err)
		}
		c.fillExtend(extendRaw)
		out = append(out, c)
	}
	return out, rows.Err()
}

// AdminListCategoriesLite 返回不含 vod_count 的分类列表，不扫 vod 表，供下拉选项与绑定面板快速渲染。
func (r *AdminOpsRepo) AdminListCategoriesLite(ctx context.Context) ([]CategoryRow, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, parent_id, name, sort,
 COALESCE(source_type_id,''), COALESCE(extend_filter,'')
FROM category ORDER BY sort, id LIMIT ?`, adminListLimit(adminListDefaultLimit))
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询分类失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CategoryRow, 0, 32)
	for rows.Next() {
		var c CategoryRow
		var extendRaw string
		if err := rows.Scan(&c.ID, &c.ParentID, &c.Name, &c.Sort, &c.SourceID, &extendRaw); err != nil {
			return nil, fmt.Errorf("mysql: 扫描分类失败: %w", err)
		}
		c.fillExtend(extendRaw)
		out = append(out, c)
	}
	return out, rows.Err()
}

// AdminSaveCategory 新增或更新分类。
func (r *AdminOpsRepo) AdminSaveCategory(ctx context.Context, c CategoryRow) (int, error) {
	sourceID := strings.TrimSpace(c.SourceID)
	extend := nullableString(vod.EncodeCategoryExtend(c.categoryExtend()))
	if c.ID == 0 {
		res, err := r.db.db.ExecContext(ctx,
			"INSERT INTO category (parent_id, name, sort, source_type_id, extend_filter) VALUES (?,?,?,?,?)",
			c.ParentID, c.Name, c.Sort, nullableString(sourceID), extend)
		if err != nil {
			return 0, fmt.Errorf("mysql: 新增分类失败: %w", err)
		}
		id, _ := res.LastInsertId()
		return int(id), nil
	}
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE category SET parent_id=?, name=?, sort=?, source_type_id=?, extend_filter=? WHERE id=?",
		c.ParentID, c.Name, c.Sort, nullableString(sourceID), extend, c.ID); err != nil {
		return 0, fmt.Errorf("mysql: 更新分类失败: %w", err)
	}
	return c.ID, nil
}

// fillExtend 把库里的 extend_filter 摊成四个逗号串，填进后台表单。
func (c *CategoryRow) fillExtend(raw string) {
	e := vod.ParseCategoryExtend(raw)
	c.ExtendArea = strings.Join(e.Area, ",")
	c.ExtendYear = strings.Join(e.Year, ",")
	c.ExtendClass = strings.Join(e.Class, ",")
	c.ExtendLang = strings.Join(e.Lang, ",")
}

// categoryExtend 把后台表单的四维逗号串拼回 domain 结构。
func (c CategoryRow) categoryExtend() vod.CategoryExtend {
	return vod.CategoryExtend{
		Area:  splitExtend(c.ExtendArea),
		Year:  splitExtend(c.ExtendYear),
		Class: splitExtend(c.ExtendClass),
		Lang:  splitExtend(c.ExtendLang),
	}
}

// extendCutset 是候选值之间的分隔符集合，与 domain 包读那一侧保持一致。
const extendCutset = ",，;；|"

// splitExtend 拆后台表单填的候选值串。
func splitExtend(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool {
		return strings.ContainsRune(extendCutset, r)
	})
}
