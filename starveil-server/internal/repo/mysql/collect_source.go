package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// 本文件是「源绑定」的读写：vod_source 的自愈、别名/合并解析、源更新时间。
// 与 collect.go 的 vod/剧集写入分开，便于单独看懂绑定规则（见 0088 表注释）。

// sourceBinding 是一次源键解析的结果。
type sourceBinding struct {
	vodID int
	found bool
}

// ensureSourceRow 在采集命中后补齐 vod_source 行（自愈）。
//
// 回填没跑到的旧片、或回填后才被采集碰到的片，都靠这一次 INSERT IGNORE 入表；
// 唯一键是 (source_site_id, source_vod_id)，重复执行无副作用。
//
// priority：如果这条源键就是 vod 行上保留的主源键，写 0（主源）；否则 100（副源）。
// 不这么分，自愈出来的主源会和副源同权，主副源元数据归属无从判断。
// source_updated_at 记「最近一次成功采集」，不是源站声明的内容时间。
func (r *CollectRepo) ensureSourceRow(ctx context.Context, vodID, sourceID, sourceVodID int) error {
	return ensureSourceRowOn(ctx, r.db.db, vodID, sourceID, sourceVodID)
}

// ensureSourceRowOn 是 ensureSourceRow 的事务版：建片与绑定要在同一事务里提交。
func ensureSourceRowOn(ctx context.Context, q sqlExecer, vodID, sourceID, sourceVodID int) error {
	if sourceID <= 0 || sourceVodID <= 0 {
		return nil
	}
	idText := strconv.FormatInt(int64(sourceVodID), 10)
	if _, err := q.ExecContext(ctx, `INSERT IGNORE INTO vod_source
 (vod_id, source_site_id, source_vod_id, priority, source_updated_at)
 SELECT v.id, ?, ?, IF(v.source_site_id = ? AND v.source_vod_id = ?, 0, 100), NOW(3)
 FROM vod v WHERE v.id = ?`,
		sourceID, idText, sourceID, idText, vodID); err != nil {
		return fmt.Errorf("mysql: 补源绑定失败: %w", err)
	}
	return nil
}

// lookupBinding 从 vod_source 解析源键，跟随 merged_into 到根。
//
// status 不过滤：duplicate 别名同样返回主作品 id（采集不该因别名再建一张卡），
// 是否追加线路由 ReplaceSource 看 status 决定。
func (r *CollectRepo) lookupBinding(ctx context.Context, sourceID, sourceVodID int) (sourceBinding, error) {
	var (
		vodID  int
		merged sql.NullInt64
	)
	err := r.db.db.QueryRowContext(ctx, `SELECT s.vod_id, v.merged_into
 FROM vod_source s LEFT JOIN vod v ON v.id = s.vod_id
 WHERE s.source_site_id = ? AND s.source_vod_id = ? LIMIT 1`,
		sourceID, strconv.FormatInt(int64(sourceVodID), 10)).Scan(&vodID, &merged)
	if errors.Is(err, sql.ErrNoRows) {
		return sourceBinding{}, nil
	}
	if err != nil {
		return sourceBinding{}, fmt.Errorf("mysql: 解析源绑定失败: %w", err)
	}
	if merged.Valid {
		root, err := r.followMerged(ctx, int(merged.Int64))
		if err != nil {
			return sourceBinding{}, err
		}
		vodID = root
	}
	return sourceBinding{vodID: vodID, found: true}, nil
}

// followMerged 跟随 merged_into 到根。合并时已 flatten，正常一跳就到；
// 上限 5 跳用于兜住手工写坏的数据（成环），别让采集无限递归。
func (r *CollectRepo) followMerged(ctx context.Context, id int) (int, error) {
	for range 5 {
		var next sql.NullInt64
		err := r.db.db.QueryRowContext(ctx,
			"SELECT merged_into FROM vod WHERE id = ?", id).Scan(&next)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, fmt.Errorf("mysql: 合并目标 %d 不存在", id)
		}
		if err != nil {
			return 0, fmt.Errorf("mysql: 读取合并链失败: %w", err)
		}
		if !next.Valid {
			return id, nil
		}
		id = int(next.Int64)
	}
	return 0, fmt.Errorf("mysql: 合并链超过 5 跳（id=%d），疑似成环", id)
}

// touchSourceRow 标记该源最近一次成功采集；行不存在时影响 0 行，由自愈路径补。
func (r *CollectRepo) touchSourceRow(ctx context.Context, sourceID, sourceVodID int) error {
	if sourceID <= 0 || sourceVodID <= 0 {
		return nil
	}
	if _, err := r.db.db.ExecContext(ctx, `UPDATE vod_source SET source_updated_at = NOW(3)
 WHERE source_site_id = ? AND source_vod_id = ?`,
		sourceID, strconv.FormatInt(int64(sourceVodID), 10)); err != nil {
		return fmt.Errorf("mysql: 更新源绑定时间失败: %w", err)
	}
	return nil
}

// sourceRowStatus 返回该源键的绑定状态；没有这一行时返回空串。
// ReplaceSource 用它区分 active（可追加线路）与 duplicate（只读别名）。
func (r *CollectRepo) sourceRowStatus(ctx context.Context, sourceID, sourceVodID int) (string, error) {
	var status string
	err := r.db.db.QueryRowContext(ctx, `SELECT status FROM vod_source
 WHERE source_site_id = ? AND source_vod_id = ?`,
		sourceID, strconv.FormatInt(int64(sourceVodID), 10)).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("mysql: 读取源绑定状态失败: %w", err)
	}
	return status, nil
}

// activeBindingCount 统计同一作品下同一采集源有多少条 active 绑定（含本条）。
//
// >1 说明后台把同源别名 promote 回来了：同一个 (vod, source_site, from) 现在由
// 多条源条目共同供给，剧集必须取并集。任何一条按自己的列表删差集，都会把
// 另一条更全的剧集删短——撤销别名不该造成数据丢失。
func (r *CollectRepo) activeBindingCount(ctx context.Context, tx *sql.Tx, vodID, sourceID int) (int, error) {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM vod_source
 WHERE vod_id = ? AND source_site_id = ? AND status = 'active'`, vodID, sourceID).Scan(&n); err != nil {
		return 0, fmt.Errorf("mysql: 统计同源绑定失败: %w", err)
	}
	return n, nil
}

// sourceIsPrimary 判断该绑定是不是这个作品的主源（active 中排序第一）。
//
// 排序键 priority ASC, id ASC：priority 只该有一个 0，id 兜住脏数据并列的情况。
// 不用 source_updated_at 做 tie-break——并列时每次采集都会把刚更新的那条顶上去，
// 主源会随采集时间来回翻。id 是创建顺序，稳定且可解释。
func (r *CollectRepo) sourceIsPrimary(ctx context.Context, vodID, sourceID, sourceVodID int) (bool, error) {
	var primary bool
	err := r.db.db.QueryRowContext(ctx, `SELECT s.id = (
  SELECT x.id FROM vod_source x
  WHERE x.vod_id = s.vod_id AND x.status = 'active'
  ORDER BY x.priority ASC, x.id ASC LIMIT 1)
 FROM vod_source s
 WHERE s.vod_id = ? AND s.source_site_id = ? AND s.source_vod_id = ? AND s.status = 'active'
 LIMIT 1`, vodID, sourceID, strconv.FormatInt(int64(sourceVodID), 10)).Scan(&primary)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("mysql: 判断主源失败: %w", err)
	}
	return primary, nil
}

// bumpVodUpdated 只在主源的剧集结构真的落库后抬高作品更新时间（newest 列表依赖它）。
func (r *CollectRepo) bumpVodUpdated(ctx context.Context, vodID int) error {
	if _, err := r.db.db.ExecContext(ctx,
		"UPDATE vod SET updated_at = NOW(3) WHERE id = ?", vodID); err != nil {
		return fmt.Errorf("mysql: 更新时间失败: %w", err)
	}
	return nil
}
