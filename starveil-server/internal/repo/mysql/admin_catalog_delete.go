package mysql

import (
	"context"
	"fmt"
)

/*
 * 分类的硬删除。
 *
 * 单独成文件的理由：admin_catalog.go 已经贴到 450 行的闸门线，而「删分类」这件事
 * 本身又是最容易出问题的一段——它要跨十来张表清理引用，改错一次就会留下悬空 id。
 * 把这段和那批引用表放在一起，改的时候只动一个文件。
 */

// AdminDeleteCategory 删除分类。
//
// force=false（默认）：分类下还有影片就拒绝，避免误点把一整类片删掉。
//
// force=true：硬删除。先清掉所有 vod_id 指向这批片的引用，再删 vod 行，
// 最后删分类本身。故意不用外键级联——历史表之间没有建外键，漏一张就会留下
// 悬空 id（客户端按 id 取详情、收藏页取封面都会 404）。
// 新增带 vod_id 列的表时，要回来补 vodRefTables。
func (r *AdminOpsRepo) AdminDeleteCategory(ctx context.Context, id int, force bool) error {
	var n int
	if err := r.db.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM vod WHERE category_id = ? AND deleted_at IS NULL", id).Scan(&n); err != nil {
		return fmt.Errorf("mysql: 统计分类影片失败: %w", err)
	}
	if n > 0 && !force {
		return fmt.Errorf("mysql: 分类下还有 %d 部影片，先移走再删", n)
	}
	if n > 0 {
		const sub = "SELECT id FROM vod WHERE category_id = ?"
		for _, table := range vodRefTables {
			if _, err := r.db.db.ExecContext(ctx,
				"DELETE FROM "+table+" WHERE vod_id IN ("+sub+")", id); err != nil {
				return fmt.Errorf("mysql: 清理 %s 失败: %w", table, err)
			}
		}
		if _, err := r.db.db.ExecContext(ctx, "DELETE FROM vod WHERE category_id = ?", id); err != nil {
			return fmt.Errorf("mysql: 删除分类下影片失败: %w", err)
		}
	}
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM category WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除分类失败: %w", err)
	}
	return nil
}

// vodRefTables 是所有带 vod_id 列的表（按 information_schema 核对过）。
// 硬删分类时先清这些，再删 vod 本身。
var vodRefTables = []string{
	"home_block_vod",
	"topic_vod",
	"banner",
	"favorite",
	"danmaku",
	"comment",
	"play_log",
	"episode_unlock",
	"vod_episode",
	"vod_facet_tag",
	"vod_play_daily",
	"ad_session",
}
