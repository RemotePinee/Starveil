package mysql

import (
	"context"
	"fmt"
	"strings"
)

/*
 * 影片的硬删除。
 *
 * 与分类硬删除（admin_catalog_delete.go）共用同一份引用表清单：
 * 两者都是"先清引用行、再删主行"，少清一张就会在收藏/播放/榜单里留下打不开的 id。
 * 区别只在条件——分类按 category_id 一次清一批，这里按选中的影片 id 清。
 */

// vodRefTables 是所有带 vod_id 列的表（按 information_schema 核对过）。
//
// 新增带 vod_id 列的表时，要回来补这里；分类硬删除与影片硬删除都读这一份，
// 只补一处就够。故意不用外键级联：历史表之间没建外键，漏一张不会报错，只会留悬空 id。
var vodRefTables = []string{ //nolint:gochecknoglobals // 只读表名清单，删表逻辑共用一份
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
	"trailer_cutout",
	"trailer_pick",
	// 源绑定与线路是 vod 的子行：留着会占住 uk_source，重新采集同一源条目时
	// 直接 1062（插不进 vod_source），而 vod 行已经不在了。
	"vod_source",
	"vod_line",
}

// 注意 vod_merge_log / vod_merge_candidate 故意不在这份清单里：
// 它们是审计与候选，硬删影片后仍要保留「曾经合并过谁、谁被拒绝过」的记录，
// 否则拆分与追责都没有依据。查候选时按 vod 表过滤 deleted_at 即可。

// AdminDeleteVods 硬删除影片：先清所有 vod_id 引用，再删 vod 行，整体一个事务。
//
// 返回实际删掉的 vod 行数（id 不存在时为 0，不报错：运营重复点一次不该看到红色报错）。
// 影片的封面/视频文件不在这里删——后台还引用着同一批上传文件时，
// 删文件会让历史装修位变空白；文件清理是独立的巡检任务。
func (r *AdminOpsRepo) AdminDeleteVods(ctx context.Context, ids []int) (int, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	//nolint:gosec // 占位符数量来自 ids 长度，值全部走参数
	placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	tx, err := r.db.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("mysql: 开启删除事务失败: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	//nolint:gosec // 表名来自本文件的固定清单，id 全部走参数
	for _, table := range vodRefTables {
		if _, err := tx.ExecContext(ctx,
			"DELETE FROM "+table+" WHERE vod_id IN ("+placeholders+")", args...); err != nil {
			return 0, fmt.Errorf("mysql: 清理 %s 失败: %w", table, err)
		}
	}
	//nolint:gosec // 占位符数量来自 ids 长度，值全部走参数
	res, err := tx.ExecContext(ctx, "DELETE FROM vod WHERE id IN ("+placeholders+")", args...)
	if err != nil {
		return 0, fmt.Errorf("mysql: 删除影片失败: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("mysql: 读取删除行数失败: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("mysql: 提交删除事务失败: %w", err)
	}
	return int(n), nil
}
