package mysql

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

const relatedCols = `SELECT v.id, v.name, v.poster, v.backdrop, v.remarks, v.year, v.area,
       v.score, v.blurb, v.category_id,
       COALESCE(c.name, '') AS category_name,
       COALESCE(p.name, '') AS parent_name,
       COALESCE(c.parent_id, 0) AS parent_id,
       COALESCE(v.class, ''), COALESCE(v.lang, ''), COALESCE(v.actor, ''), COALESCE(v.director, ''),
       v.hits
FROM vod v
LEFT JOIN category c ON c.id = v.category_id
LEFT JOIN category p ON p.id = c.parent_id`

// smartRelated 基于基准片的多维属性从多条走索引的候选流收集影片，
// 再在领域层按同地区/同语言/同主创/年代接近度与封面完整度排序，兼容 MySQL 5.7。
func (r *VodRepo) smartRelated(ctx context.Context, id, limit int) ([]vod.Item, error) { //nolint:cyclop // 基线遗留复杂度；拆分属业务重构，另排任务，本次不动业务逻辑
	if id <= 0 || limit <= 0 {
		return nil, nil
	}
	target, found, err := r.loadRelatedTarget(ctx, id)
	if err != nil || !found || target.CategoryID <= 0 {
		return nil, err
	}

	cats, err := r.Categories(ctx)
	if err != nil {
		cats = nil
	}
	filterCats, shortPlayCats := r.loadRelatedSettings(ctx)
	target.ShortPlayIDs = expandList(cats, shortPlayCats)
	excludeCats := expandList(cats, filterCats)

	siblings := relatedSiblings(cats, target.CategoryID, target.ParentID)
	var pool []vod.RelatedCandidate

	// 1. 同子分类榜单序（走 idx_vod_cat_rank）与近期入库（走 idx_vod_pub_cat_updated）
	if rows, err := r.queryRelatedDirect(ctx, target.CategoryID, id, "v.hits DESC, v.score DESC, v.year DESC, v.id DESC", 45); err == nil {
		pool = append(pool, rows...)
	}
	if rows, err := r.queryRelatedDirect(ctx, target.CategoryID, id, "v.updated_at DESC, v.id DESC", 45); err == nil {
		pool = append(pool, rows...)
	}

	// 2. 同地区 / 同语言倒排索引（走 vod_facet_tag 主键，解决老库 updated_at 下欧美电影混入日漫问题）
	for _, area := range facetAreaCandidates(target.Area) {
		if rows, err := r.queryRelatedFacet(ctx, 1, area, siblings, id, 60); err == nil {
			pool = append(pool, rows...)
		}
	}
	if lang := primaryToken(target.Lang); lang != "" {
		if rows, err := r.queryRelatedFacet(ctx, 4, lang, siblings, id, 45); err == nil {
			pool = append(pool, rows...)
		}
	}

	// 3. 若候选仍不够充裕，补充同父分类的其它子分类热片（每个子分类限额 UNION ALL 走 idx_vod_cat_rank）
	if len(pool) < limit*2 && len(siblings) > 1 {
		if rows, err := r.queryRelatedSiblings(ctx, siblings, target.CategoryID, id, 24); err == nil {
			pool = append(pool, rows...)
		}
	}

	return vod.RankRelated(target, pool, excludeCats, limit), nil
}

func (r *VodRepo) loadRelatedTarget(ctx context.Context, id int) (vod.RelatedTarget, bool, error) {
	var t vod.RelatedTarget
	err := r.db.db.QueryRowContext(ctx, `SELECT v.id, v.category_id, COALESCE(c.parent_id, 0), v.name,
       COALESCE(v.class, ''), COALESCE(v.area, ''), COALESCE(v.year, ''),
       COALESCE(v.lang, ''), COALESCE(v.actor, ''), COALESCE(v.director, '')
FROM vod v
LEFT JOIN category c ON c.id = v.category_id
WHERE v.id = ? AND v.deleted_at IS NULL AND v.status = 'published'`, id).Scan(
		&t.ID, &t.CategoryID, &t.ParentID, &t.Name,
		&t.Class, &t.Area, &t.Year, &t.Lang, &t.Actor, &t.Director,
	)
	if err == sql.ErrNoRows {
		return t, false, nil
	}
	if err != nil {
		return t, false, fmt.Errorf("mysql: 读取相关推荐基准失败: %w", err)
	}
	return t, true, nil
}

func (r *VodRepo) loadRelatedSettings(ctx context.Context) (filterIDs, shortPlayIDs []int) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT key_name, val FROM setting WHERE key_name IN ('filter_type_id','shortplay_type_id')")
	if err != nil {
		return nil, nil
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var k, v string
		if rows.Scan(&k, &v) != nil {
			continue
		}
		switch k {
		case "filter_type_id":
			filterIDs = splitIDsCSV(v)
		case "shortplay_type_id":
			shortPlayIDs = splitIDsCSV(v)
		}
	}
	return filterIDs, shortPlayIDs
}

func (r *VodRepo) queryRelatedDirect(ctx context.Context, catID, excludeID int, order string, limit int) ([]vod.RelatedCandidate, error) {
	//nolint:gosec // order 来自内部白名单字面量
	sqlText := relatedCols + `
WHERE v.category_id = ?
  AND v.status = 'published'
  AND v.deleted_at IS NULL
  AND v.id <> ?
ORDER BY ` + order + `
LIMIT ?`
	rows, err := r.db.db.QueryContext(ctx, sqlText, catID, excludeID, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanRelatedCandidates(rows)
}

func (r *VodRepo) queryRelatedFacet(ctx context.Context, dim int, val string, catIDs []int, excludeID, limit int) ([]vod.RelatedCandidate, error) {
	if len(catIDs) == 0 {
		return nil, nil
	}
	args := make([]any, 0, len(catIDs)+4)
	args = append(args, dim, val, excludeID)
	for _, cid := range catIDs {
		args = append(args, cid)
	}
	args = append(args, limit)
	//nolint:gosec // 占位符数量来自 catIDs 长度，值全部走参数
	sqlText := `SELECT v.id, v.name, v.poster, v.backdrop, v.remarks, v.year, v.area,
       v.score, v.blurb, v.category_id,
       COALESCE(c.name, '') AS category_name,
       COALESCE(p.name, '') AS parent_name,
       COALESCE(c.parent_id, 0) AS parent_id,
       COALESCE(v.class, ''), COALESCE(v.lang, ''), COALESCE(v.actor, ''), COALESCE(v.director, ''),
       v.hits
FROM vod_facet_tag ft
JOIN vod v ON v.id = ft.vod_id
LEFT JOIN category c ON c.id = v.category_id
LEFT JOIN category p ON p.id = c.parent_id
WHERE ft.dim = ?
  AND ft.val = ?
  AND v.status = 'published'
  AND v.deleted_at IS NULL
  AND v.id <> ?
  AND v.category_id IN (` + placeholders(len(catIDs)) + `)
ORDER BY ft.vod_id DESC
LIMIT ?`
	rows, err := r.db.db.QueryContext(ctx, sqlText, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanRelatedCandidates(rows)
}

func (r *VodRepo) queryRelatedSiblings(ctx context.Context, siblings []int, selfCatID, excludeID, perCat int) ([]vod.RelatedCandidate, error) {
	parts := make([]string, 0, len(siblings))
	args := make([]any, 0, len(siblings)*3)
	for _, cid := range siblings {
		if cid == selfCatID {
			continue
		}
		parts = append(parts, `(`+relatedCols+`
WHERE v.category_id = ? AND v.status = 'published' AND v.deleted_at IS NULL AND v.id <> ?
ORDER BY v.hits DESC, v.score DESC, v.year DESC, v.id DESC LIMIT ?)`)
		args = append(args, cid, excludeID, perCat)
		if len(parts) >= 8 {
			break
		}
	}
	if len(parts) == 0 {
		return nil, nil
	}
	//nolint:gosec // UNION ALL 各子句均为常量结构
	rows, err := r.db.db.QueryContext(ctx, strings.Join(parts, "\nUNION ALL\n"), args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	return scanRelatedCandidates(rows)
}

func scanRelatedCandidates(rows *sql.Rows) ([]vod.RelatedCandidate, error) {
	var out []vod.RelatedCandidate
	for rows.Next() {
		var c vod.RelatedCandidate
		if err := rows.Scan(
			&c.ID, &c.Name, &c.Poster, &c.Backdrop, &c.Remarks, &c.Year, &c.Area,
			&c.Score, &c.Blurb, &c.CategoryID, &c.Category, &c.ParentName,
			&c.ParentID, &c.Class, &c.Lang, &c.Actor, &c.Director, &c.Hits,
		); err != nil {
			return nil, fmt.Errorf("mysql: 扫描相关候选失败: %w", err)
		}
		var n float64
		_, _ = fmt.Sscan(strings.TrimSpace(c.Score), &n)
		c.ScoreNum = n
		out = append(out, c)
	}
	return out, rows.Err()
}

func relatedSiblings(cats []vod.Category, catID, parentID int) []int {
	root := parentID
	if root == 0 {
		root = catID
	}
	if expanded := vod.ExpandCategories(cats, root); len(expanded) > 0 {
		return expanded
	}
	return []int{catID}
}

func expandList(cats []vod.Category, seeds []int) []int {
	var out []int
	seen := make(map[int]bool)
	for _, s := range seeds {
		for _, id := range vod.ExpandCategories(cats, s) {
			if !seen[id] {
				seen[id] = true
				out = append(out, id)
			}
		}
		if s > 0 && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func splitIDsCSV(raw string) []int {
	var out []int
	for _, part := range strings.Split(raw, ",") {
		var id int
		if _, err := fmt.Sscan(strings.TrimSpace(part), &id); err == nil && id > 0 {
			out = append(out, id)
		}
	}
	return out
}

func primaryToken(raw string) string {
	for _, sep := range []string{",", "，", "/", "、", " "} {
		if idx := strings.Index(raw, sep); idx >= 0 {
			raw = raw[:idx]
		}
	}
	return strings.TrimSpace(raw)
}

func facetAreaCandidates(raw string) []string {
	p := primaryToken(raw)
	if p == "" {
		return nil
	}
	if p == "大陆" || p == "内地" || p == "中国" || p == "中国内地" || p == "国产" {
		if p != "中国大陆" {
			return []string{p, "中国大陆"}
		}
		return []string{"中国大陆", "大陆"}
	}
	return []string{p}
}
