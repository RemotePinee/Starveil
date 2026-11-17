// AdminOpsRepo 的采集绑定入口。
//
// 绑定逻辑在 CollectRepo 上（采集 worker 也用同一份），
// 这里只做委托，避免两套 SQL 各自漂移。
package mysql

import (
	"context"
	"fmt"
)

// binds 复用 CollectRepo 的实现。
func (r *AdminOpsRepo) binds() *CollectRepo { return &CollectRepo{db: r.db} }

// ListCollectBinds 列出绑定。
func (r *AdminOpsRepo) ListCollectBinds(ctx context.Context, sourceID int) ([]CollectBindRow, error) {
	return r.binds().ListCollectBinds(ctx, sourceID)
}

// SaveCollectBind 保存绑定。
func (r *AdminOpsRepo) SaveCollectBind(ctx context.Context, b CollectBindRow) error {
	return r.binds().SaveCollectBind(ctx, b)
}

// DeleteCollectBind 解绑。
func (r *AdminOpsRepo) DeleteCollectBind(ctx context.Context, sourceID, sourceTypeID int) error {
	return r.binds().DeleteCollectBind(ctx, sourceID, sourceTypeID)
}

// ClearCollectBinds 清空某源的全部绑定。
func (r *AdminOpsRepo) ClearCollectBinds(ctx context.Context, sourceID int) (int64, error) {
	return r.binds().ClearCollectBinds(ctx, sourceID)
}

// BoundTypeIDs 返回该源已绑定的源分类 id 集合。
//
// 预览页用它给每条打「已绑/未绑」：没绑的条目采集时会被 worker 直接跳过，
// 一条 SQL 换掉逐条查询。
func (r *AdminOpsRepo) BoundTypeIDs(ctx context.Context, sourceID int) (map[int]bool, error) {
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
