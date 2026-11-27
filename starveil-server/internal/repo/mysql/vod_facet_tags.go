package mysql

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

const (
	facetDimReady = 0
	facetDimArea  = 1
	facetDimYear  = 2
	facetDimClass = 3
	facetDimLang  = 4

	facetReadyVal      = "__ready__"
	facetBackfillBatch = 1500
	facetTagBatchRows  = 1500
)

type facetTagTuple struct {
	dim   uint8
	val   string
	vodID int
}

// facetTagTableExists 探测 vod_facet_tag 表是否已建好（带实例级缓存）。
func facetTagTableExists(ctx context.Context, db *DB) bool {
	if db == nil || db.db == nil {
		return false
	}
	switch db.facetTableChecked.Load() {
	case 1:
		return true
	case 2:
		return false
	}
	var n int
	err := db.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM information_schema.TABLES
 WHERE TABLE_SCHEMA = DATABASE() AND TABLE_NAME = 'vod_facet_tag'`).Scan(&n)
	if err != nil {
		return false
	}
	if n > 0 {
		db.facetTableChecked.Store(1)
		return true
	}
	db.facetTableChecked.Store(2)
	return false
}

// facetTagsReady 判断 vod_facet_tag 是否已完成首轮同步，可用于筛选与维度聚合。
//
// 只认哨兵行 (dim=0, val='__ready__', vod_id=0)：EnsureFacetTags 全部批次写完后才落该行，
// 防止首次同步途中（表里已有部分行但还没全）切过去，把不完整的维度聚合进缓存。
func facetTagsReady(ctx context.Context, db *DB) bool {
	if db == nil || db.db == nil {
		return false
	}
	if db.facetTagsReady.Load() {
		return true
	}
	now := time.Now().Unix()
	last := db.facetTagsCheckedAt.Load()
	if now-last < 10 {
		return false
	}
	db.facetTagsCheckedAt.Store(now)
	if !facetTagTableExists(ctx, db) {
		return false
	}
	var one int
	err := db.db.QueryRowContext(ctx,
		"SELECT 1 FROM vod_facet_tag WHERE dim = ? AND val = ? AND vod_id = 0 LIMIT 1",
		facetDimReady, facetReadyVal).Scan(&one)
	if err == nil {
		db.facetTagsReady.Store(true)
		return true
	}
	return false
}

// EnsureFacetTags 在服务启动后确保 vod_facet_tag 已从 vod 同步完成（幂等）。
func (r *VodRepo) EnsureFacetTags(ctx context.Context) error {
	if r == nil || r.db == nil || !facetTagTableExists(ctx, r.db) {
		return nil
	}
	var one int
	err := r.db.db.QueryRowContext(ctx,
		"SELECT 1 FROM vod_facet_tag WHERE dim = ? AND val = ? AND vod_id = 0 LIMIT 1",
		facetDimReady, facetReadyVal).Scan(&one)
	if err == nil {
		r.db.facetTagsReady.Store(true)
		return nil
	}
	if err != sql.ErrNoRows {
		return fmt.Errorf("mysql: 检查 vod_facet_tag 失败: %w", err)
	}

	lastID := 0
	for {
		batch, nextID, err := r.readFacetSeedBatch(ctx, lastID, facetBackfillBatch)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			break
		}
		if err := insertFacetTagBatches(ctx, r.db, batch); err != nil {
			return err
		}
		lastID = nextID
	}
	if _, err := r.db.db.ExecContext(ctx,
		"INSERT IGNORE INTO vod_facet_tag (dim, val, vod_id) VALUES (?, ?, 0)",
		facetDimReady, facetReadyVal); err != nil {
		return fmt.Errorf("mysql: 写入 vod_facet_tag 就绪标记失败: %w", err)
	}
	r.db.facetTagsReady.Store(true)
	return nil
}

func (r *VodRepo) readFacetSeedBatch(ctx context.Context, afterID, limit int) ([]facetTagTuple, int, error) {
	rows, err := r.db.db.QueryContext(ctx, `SELECT id, COALESCE(area_list,''), COALESCE(year_list,''),
 COALESCE(class_list,''), COALESCE(lang_list,'')
FROM vod
WHERE id > ? AND status = 'published' AND deleted_at IS NULL
  AND (area_list IS NOT NULL OR year_list IS NOT NULL OR class_list IS NOT NULL OR lang_list IS NOT NULL)
ORDER BY id LIMIT ?`, afterID, limit)
	if err != nil {
		return nil, afterID, fmt.Errorf("mysql: 读取维度种子批失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]facetTagTuple, 0, limit*3)
	lastID := afterID
	for rows.Next() {
		var (
			id                           int
			areaJSON, yearJSON, cls, lng string
		)
		if err := rows.Scan(&id, &areaJSON, &yearJSON, &cls, &lng); err != nil {
			return nil, lastID, fmt.Errorf("mysql: 扫描维度种子失败: %w", err)
		}
		lastID = id
		out = appendJSONFacetTags(out, id, facetDimArea, areaJSON)
		out = appendJSONFacetTags(out, id, facetDimYear, yearJSON)
		out = appendJSONFacetTags(out, id, facetDimClass, cls)
		out = appendJSONFacetTags(out, id, facetDimLang, lng)
	}
	return out, lastID, rows.Err()
}

func appendJSONFacetTags(dst []facetTagTuple, vodID int, dim uint8, rawJSON string) []facetTagTuple {
	if rawJSON == "" {
		return dst
	}
	var vals []string
	if err := json.Unmarshal([]byte(rawJSON), &vals); err != nil {
		return dst
	}
	for _, v := range vals {
		if v != "" && len([]rune(v)) <= 32 {
			dst = append(dst, facetTagTuple{dim: dim, val: v, vodID: vodID})
		}
	}
	return dst
}

// syncVodFacetTags 在采集写入/更新影片时同步刷新该片的 vod_facet_tag 行。
func syncVodFacetTags(ctx context.Context, db *DB, vodID int, area, year, class, lang string) error {
	if vodID <= 0 || !facetTagTableExists(ctx, db) {
		return nil
	}
	if _, err := db.db.ExecContext(ctx, "DELETE FROM vod_facet_tag WHERE vod_id = ?", vodID); err != nil {
		return fmt.Errorf("mysql: 清理影片维度标签失败: %w", err)
	}
	var tuples []facetTagTuple
	for _, spec := range []struct {
		dim uint8
		raw string
	}{
		{facetDimArea, area},
		{facetDimYear, year},
		{facetDimClass, class},
		{facetDimLang, lang},
	} {
		for _, v := range vod.SplitValues(spec.raw) {
			tuples = append(tuples, facetTagTuple{dim: spec.dim, val: v, vodID: vodID})
		}
	}
	if len(tuples) == 0 {
		return nil
	}
	return insertFacetTagBatches(ctx, db, tuples)
}

func insertFacetTagBatches(ctx context.Context, db *DB, tuples []facetTagTuple) error {
	for start := 0; start < len(tuples); start += facetTagBatchRows {
		end := start + facetTagBatchRows
		if end > len(tuples) {
			end = len(tuples)
		}
		chunk := tuples[start:end]
		var sb strings.Builder
		sb.WriteString("INSERT IGNORE INTO vod_facet_tag (dim, val, vod_id) VALUES ")
		args := make([]any, 0, len(chunk)*3)
		for i, t := range chunk {
			if i > 0 {
				sb.WriteByte(',')
			}
			sb.WriteString("(?,?,?)")
			args = append(args, t.dim, t.val, t.vodID)
		}
		if _, err := db.db.ExecContext(ctx, sb.String(), args...); err != nil {
			return fmt.Errorf("mysql: 写入 vod_facet_tag 失败: %w", err)
		}
	}
	return nil
}
