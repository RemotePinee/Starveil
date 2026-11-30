package mysql

import (
	"context"
	"fmt"
)

// InsertClientEvent 落一条客户端埋点；只允许白名单事件，字段由 service 校验。
func (r *AccountRepo) InsertClientEvent(ctx context.Context, event string, vodID int, target, position, platform string) error {
	_, err := r.db.db.ExecContext(ctx, `INSERT INTO client_event (event, vod_id, target, position, platform)
 VALUES (?, NULLIF(?, 0), ?, ?, ?)`, event, vodID, target, position, platform)
	if err != nil {
		return fmt.Errorf("mysql: 写埋点失败: %w", err)
	}
	return nil
}
