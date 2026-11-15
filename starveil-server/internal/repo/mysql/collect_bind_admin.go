// AdminOpsRepo 的采集绑定入口。
//
// 绑定逻辑在 CollectRepo 上（采集 worker 也用同一份），
// 这里只做委托，避免两套 SQL 各自漂移。
package mysql

import "context"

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
