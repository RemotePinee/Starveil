// 采集分类绑定：对齐苹果 CMS 的 application/extra/bind.php。
//
// 那份配置的语义是：键 `{cjflag}_{源分类id}` → 本地 type_id，
// 采集时查不到就把该条判为"分类未绑定"直接拒收，绝不按名字猜。
// 这里用一张表存同样的映射，并按 source_id 隔离（每个源各配各的）。
package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// CollectBindRow 是一条绑定记录。
type CollectBindRow struct {
	ID             int    `json:"id"`
	SourceID       int    `json:"source_id"`
	Cjflag         string `json:"cjflag"`
	SourceTypeID   int    `json:"source_type_id"`
	SourceTypeName string `json:"source_type_name"`
	LocalTypeID    int    `json:"local_type_id"`
	LocalTypeName  string `json:"local_type_name"`
}

// ListCollectBinds 列出某个采集源的绑定；sourceID 为 0 时列全部。
func (r *CollectRepo) ListCollectBinds(ctx context.Context, sourceID int) ([]CollectBindRow, error) {
	q := `SELECT b.id, b.source_id, b.cjflag, b.source_type_id, b.source_type_name,
       b.local_type_id, COALESCE(c.name,'')
 FROM collect_bind b LEFT JOIN category c ON c.id = b.local_type_id`
	args := []any{}
	if sourceID > 0 {
		q += " WHERE b.source_id = ?"
		args = append(args, sourceID)
	}
	q += " ORDER BY b.source_id, b.source_type_id"
	rows, err := r.db.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询采集绑定失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make([]CollectBindRow, 0, 16)
	for rows.Next() {
		var b CollectBindRow
		if err := rows.Scan(&b.ID, &b.SourceID, &b.Cjflag, &b.SourceTypeID,
			&b.SourceTypeName, &b.LocalTypeID, &b.LocalTypeName); err != nil {
			return nil, fmt.Errorf("mysql: 读取采集绑定失败: %w", err)
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

// SaveCollectBind 写入/更新一条绑定；local_type_id <= 0 表示解绑（删掉这行）。
func (r *CollectRepo) SaveCollectBind(ctx context.Context, b CollectBindRow) error {
	if b.LocalTypeID <= 0 {
		return r.DeleteCollectBind(ctx, b.SourceID, b.SourceTypeID)
	}
	_, err := r.db.db.ExecContext(ctx, `INSERT INTO collect_bind
 (source_id, cjflag, source_type_id, source_type_name, local_type_id)
 VALUES (?,?,?,?,?)
 ON DUPLICATE KEY UPDATE cjflag = VALUES(cjflag),
   source_type_name = VALUES(source_type_name), local_type_id = VALUES(local_type_id)`,
		b.SourceID, b.Cjflag, b.SourceTypeID, b.SourceTypeName, b.LocalTypeID)
	if err != nil {
		return fmt.Errorf("mysql: 保存采集绑定失败: %w", err)
	}
	return nil
}

// DeleteCollectBind 解绑一条。
func (r *CollectRepo) DeleteCollectBind(ctx context.Context, sourceID, sourceTypeID int) error {
	if _, err := r.db.db.ExecContext(ctx,
		"DELETE FROM collect_bind WHERE source_id = ? AND source_type_id = ?",
		sourceID, sourceTypeID); err != nil {
		return fmt.Errorf("mysql: 删除采集绑定失败: %w", err)
	}
	return nil
}

// ClearCollectBinds 清空某个采集源的全部绑定（对齐苹果 CMS 的 clearbind）。
// 返回删掉的行数，方便前端提示"清了几条"。
func (r *CollectRepo) ClearCollectBinds(ctx context.Context, sourceID int) (int64, error) {
	res, err := r.db.db.ExecContext(ctx, "DELETE FROM collect_bind WHERE source_id = ?", sourceID)
	if err != nil {
		return 0, fmt.Errorf("mysql: 清空采集绑定失败: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// BoundTypeIDs 返回该源已绑定的源分类 id 集合。
//
// 预览页用它给每条打「已绑/未绑」，一条 SQL 换掉逐条查询。
func (r *CollectRepo) BoundTypeIDs(ctx context.Context, sourceID int) (map[int]bool, error) {
	rows, err := r.db.db.QueryContext(ctx,
		"SELECT source_type_id FROM collect_bind WHERE source_id = ?", sourceID)
	if err != nil {
		return nil, fmt.Errorf("mysql: 查询采集绑定失败: %w", err)
	}
	defer func() { _ = rows.Close() }()

	out := make(map[int]bool, 16)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("mysql: 扫描采集绑定失败: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

// BoundCategory 返回源分类对应的本地分类；未绑定返回 0,false。
func (r *CollectRepo) BoundCategory(ctx context.Context, sourceID, sourceTypeID int) (int, bool, error) {
	var id int
	err := r.db.db.QueryRowContext(ctx,
		"SELECT local_type_id FROM collect_bind WHERE source_id = ? AND source_type_id = ? LIMIT 1",
		sourceID, sourceTypeID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("mysql: 查询采集绑定失败: %w", err)
	}
	return id, id > 0, nil
}
