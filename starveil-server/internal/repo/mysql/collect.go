package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/RemotePinee/starveil-server/internal/domain/vod"
)

// CollectRepo 是采集写库所需的能力。
type CollectRepo struct {
	db *DB
}

// NewCollectRepo 构造仓库。
func NewCollectRepo(db *DB) *CollectRepo { return &CollectRepo{db: db} }

// CategoryID 按名称取分类 id，不存在则创建（采集源分类名千奇百怪，必须能自建）。
func (r *CollectRepo) CategoryID(ctx context.Context, name string) (int, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "未分类"
	}
	var id int
	err := r.db.db.QueryRowContext(ctx, "SELECT id FROM category WHERE name = ? LIMIT 1", name).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("mysql: 查询分类失败: %w", err)
	}
	res, ierr := r.db.db.ExecContext(ctx,
		"INSERT INTO category (name, parent_id, sort) VALUES (?, 0, 0)", name)
	if ierr != nil {
		// 并发下可能已被别的 worker 建好
		if qerr := r.db.db.QueryRowContext(ctx,
			"SELECT id FROM category WHERE name = ? LIMIT 1", name).Scan(&id); qerr == nil {
			return id, nil
		}
		return 0, fmt.Errorf("mysql: 建分类失败: %w", ierr)
	}
	newID, _ := res.LastInsertId()
	return int(newID), nil
}

// UpsertVod 按 source_vod_id 幂等写入影片，返回本地 id。
func (r *CollectRepo) UpsertVod(ctx context.Context, in VodUpsert) (int, error) {
	if in.SourceVodID > 0 {
		if id, ok, err := r.findBySourceID(ctx, in); err != nil {
			return 0, err
		} else if ok {
			return id, nil
		}
	}
	res, err := r.db.db.ExecContext(ctx, `INSERT INTO vod
 (name, category_id, poster, remarks, year, area, score, content, hits, status, source_vod_id)
 VALUES (?,?,?,?,?,?,?,?,?, 'published', ?)`,
		in.Name, in.CategoryID, in.Poster, in.Remarks, in.Year, in.Area, in.Score, in.Content, in.Hits,
		nullableID(in.SourceVodID))
	if err != nil {
		return 0, fmt.Errorf("mysql: 新增影片失败: %w", err)
	}
	id, _ := res.LastInsertId()
	return int(id), nil
}

// findBySourceID 命中已有影片时就地更新并返回 id。
func (r *CollectRepo) findBySourceID(ctx context.Context, in VodUpsert) (int, bool, error) {
	var id int
	err := r.db.db.QueryRowContext(ctx,
		"SELECT id FROM vod WHERE source_vod_id = ? LIMIT 1", in.SourceVodID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("mysql: 查询影片失败: %w", err)
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE vod SET name=?, category_id=?, poster=?,
 remarks=?, year=?, area=?, score=?, content=?, hits=?, status='published', updated_at=NOW(3)
 WHERE id=?`, in.Name, in.CategoryID, in.Poster, in.Remarks, in.Year, in.Area, in.Score,
		in.Content, in.Hits, id); err != nil {
		return 0, false, fmt.Errorf("mysql: 更新影片失败: %w", err)
	}
	return id, true, nil
}

// VodUpsert 是采集写入参数。
type VodUpsert struct {
	Name        string
	CategoryID  int
	Poster      string
	Remarks     string
	Year        string
	Area        string
	Score       float64
	Content     string
	Hits        int
	SourceVodID int
}

// ReplaceEpisodes 用采集结果整体替换剧集。
func (r *CollectRepo) ReplaceEpisodes(ctx context.Context, vodID int, sources []vod.Source) error {
	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("mysql: 开启事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, "DELETE FROM vod_episode WHERE vod_id = ?", vodID); err != nil {
		return fmt.Errorf("mysql: 清空剧集失败: %w", err)
	}
	for _, src := range sources {
		for _, ep := range src.Episodes {
			if _, err := tx.ExecContext(ctx, `INSERT INTO vod_episode
 (vod_id, source_index, source_name, episode_no, title, url) VALUES (?,?,?,?,?,?)`,
				vodID, src.Index, src.From, ep.Number, ep.Title, ep.URL); err != nil {
				return fmt.Errorf("mysql: 写剧集失败: %w", err)
			}
		}
	}
	return tx.Commit()
}

// TouchVodUpdated 更新影片的 updated_at（采集到但没有剧集变化时也要体现"刚采过"）。
func (r *CollectRepo) TouchVodUpdated(ctx context.Context, vodID int) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE vod SET updated_at = NOW(3) WHERE id = ?", vodID); err != nil {
		return fmt.Errorf("mysql: 更新时间失败: %w", err)
	}
	return nil
}

func nullableID(id int) any {
	if id > 0 {
		return id
	}
	return nil
}

// CreateJob / FinishJob / ListJobs 让采集 worker 复用后台的历史记录方法。
func (r *CollectRepo) CreateJob(ctx context.Context, sourceID int, url string, pages int) (int64, error) {
	return NewAdminOpsRepo(r.db).CreateCollectJob(ctx, sourceID, url, pages)
}

// FinishJob 落任务结果。
func (r *CollectRepo) FinishJob(ctx context.Context, id int64, imported, attempts int, status, errText string) error {
	return NewAdminOpsRepo(r.db).FinishCollectJob(ctx, id, imported, attempts, status, errText)
}
