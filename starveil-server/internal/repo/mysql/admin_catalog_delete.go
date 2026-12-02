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
				"DELETE FROM "+table+" WHERE vod_id IN ("+sub+")", id); err != nil { //nolint:gosec // table 来自 vodRefTables 白名单，sub 是常量，id 参数化

				return fmt.Errorf("mysql: 清理 %s 失败: %w", table, err)
			}
		}
		if _, err := r.db.db.ExecContext(ctx, "DELETE FROM vod WHERE category_id = ?", id); err != nil {
			return fmt.Errorf("mysql: 删除分类下影片失败: %w", err)
		}
	}
	// 分类删掉后，所有指向它的引用都成悬空 id：MySQL 没建外键，谁也拦不住。
	// - collect_bind：下一次采集仍按 local_type_id 取分类，影片会写进不存在的分类，
	//   前端按分类筛永远查不到。绑定直接删，采集侧走「分类未绑定」跳过。
	// - banner / home_block / home_link：category_id > 0 表示只在那个分类下展示，
	//   归零回到「不限分类」，比留悬空 id 更符合「分类没了，入口回全局」。
	for _, q := range []string{
		"DELETE FROM collect_bind WHERE local_type_id = ?",
		"UPDATE banner SET category_id = 0 WHERE category_id = ?",
		"UPDATE home_block SET category_id = 0 WHERE category_id = ?",
		"UPDATE home_link SET category_id = 0 WHERE category_id = ?",
	} {
		if _, err := r.db.db.ExecContext(ctx, q, id); err != nil {
			return fmt.Errorf("mysql: 清理分类引用失败: %w", err)
		}
	}
	if _, err := r.db.db.ExecContext(ctx, "DELETE FROM category WHERE id = ?", id); err != nil {
		return fmt.Errorf("mysql: 删除分类失败: %w", err)
	}
	return nil
}

// vodRefTables 在 admin_vod_delete.go：分类硬删除与影片硬删除共用同一份引用表清单。
