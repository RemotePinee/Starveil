package mysql

import (
	"context"
	"database/sql"
	"fmt"
)

// 合并引用表：冲突行先存档（vod_merge_ref），再删/搬。
//
// 存档只覆盖「会被删除的行」；搬运行（vod_id 改了但不删）不属于存档范围。
// 拆分按 merge_id 把这些行插回源作品，存活行留在目标。

func moveRefs(ctx context.Context, tx *sql.Tx, mergeID int64, target, source int) error {
	if err := mergeUserRefs(ctx, tx, mergeID, target, source); err != nil {
		return err
	}
	return mergeContentRefs(ctx, tx, mergeID, target, source)
}

// mergeUserRefs 处理有唯一键的用户数据（先归档冲突，再搬）。
func mergeUserRefs(ctx context.Context, tx *sql.Tx, mergeID int64, target, source int) error {
	if err := mergeFavorites(ctx, tx, mergeID, target, source); err != nil {
		return err
	}
	if err := mergePlayLogs(ctx, tx, mergeID, target, source); err != nil {
		return err
	}
	return mergeUnlocks(ctx, tx, mergeID, target, source)
}

// mergeContentRefs 处理装修/专题/预告/统计类引用。
func mergeContentRefs(ctx context.Context, tx *sql.Tx, mergeID int64, target, source int) error {
	if err := mergeHomeBlocks(ctx, tx, mergeID, target, source); err != nil {
		return err
	}
	if err := mergeTopicVods(ctx, tx, mergeID, target, source); err != nil {
		return err
	}
	if err := mergeTrailerRows(ctx, tx, mergeID, target, source); err != nil {
		return err
	}
	if err := mergePlayDaily(ctx, tx, target, source); err != nil {
		return err
	}
	if err := moveFacetTags(ctx, tx, target, source); err != nil {
		return err
	}
	for _, table := range []string{"banner", "comment", "ad_session"} {
		//nolint:gosec // 表名来自本函数的常量清单，值全部走参数
		if _, err := tx.ExecContext(ctx,
			"UPDATE "+table+" SET vod_id = ? WHERE vod_id = ?", target, source); err != nil {
			return fmt.Errorf("mysql: 迁移 %s 失败: %w", table, err)
		}
	}
	return nil
}

// archiveSelect 把一行 SELECT 的结果写进存档；SELECT 的第一列必须是 ?, '表名', JSON_OBJECT(...)。
func archiveSelect(ctx context.Context, tx *sql.Tx, mergeID int64, selectSQL string, args ...any) error {
	//nolint:gosec // selectSQL 只由本文件的常量片段拼成，值全部走参数
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO vod_merge_ref (merge_id, table_name, row_json) "+selectSQL,
		append([]any{mergeID}, args...)...); err != nil {
		return fmt.Errorf("mysql: 归档冲突行失败: %w", err)
	}
	return nil
}

//nolint:dupl // 三类唯一键的胜负条件与 JSON 列不同，抽象只会把条件堆成参数
func mergeFavorites(ctx context.Context, tx *sql.Tx, mergeID int64, target, source int) error {
	// 保留最早收藏（并列 id 小）；两侧都可能输，输的一侧归档后删除，否则拆回会丢更早的那条。
	srcLoser := `(f.created_at > t.created_at OR (f.created_at = t.created_at AND f.id > t.id))`
	tgtLoser := `(t.created_at > f.created_at OR (t.created_at = f.created_at AND t.id > f.id))`
	srcJoin := ` FROM favorite f JOIN favorite t ON t.account_id = f.account_id AND t.vod_id = ?
 WHERE f.vod_id = ? AND ` + srcLoser
	tgtJoin := ` FROM favorite t JOIN favorite f ON f.account_id = t.account_id AND f.vod_id = ?
 WHERE t.vod_id = ? AND ` + tgtLoser
	if err := archiveSelect(ctx, tx, mergeID, `SELECT ?, 'favorite', JSON_OBJECT(
 'id', f.id, 'account_id', f.account_id, 'vod_id', f.vod_id, 'created_at', f.created_at)`+srcJoin,
		target, source); err != nil {
		return err
	}
	if err := archiveSelect(ctx, tx, mergeID, `SELECT ?, 'favorite', JSON_OBJECT(
 'id', t.id, 'account_id', t.account_id, 'vod_id', t.vod_id, 'created_at', t.created_at)`+tgtJoin,
		source, target); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE f`+srcJoin, target, source); err != nil {
		return fmt.Errorf("mysql: 去重收藏失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE t`+tgtJoin, source, target); err != nil {
		return fmt.Errorf("mysql: 去重收藏失败: %w", err)
	}
	_, err := tx.ExecContext(ctx, "UPDATE favorite SET vod_id = ? WHERE vod_id = ?", target, source)
	return wrapMoveErr(err, "收藏")
}

//nolint:dupl // 三类唯一键的胜负条件与 JSON 列不同，抽象只会把条件堆成参数
func mergePlayLogs(ctx context.Context, tx *sql.Tx, mergeID int64, target, source int) error {
	// 两侧都可能输：源更新就删目标行，目标更新就删源行；否则改 vod_id 会撞 uk_account_vod_ep。
	// 同一账号的同一集才互斥：不同集各有各的断点。
	srcLoser := `(f.updated_at < t.updated_at OR (f.updated_at = t.updated_at AND f.position_seconds < t.position_seconds)
 OR (f.updated_at = t.updated_at AND f.position_seconds = t.position_seconds AND f.id < t.id))`
	tgtLoser := `(t.updated_at < f.updated_at OR (t.updated_at = f.updated_at AND t.position_seconds < f.position_seconds)
 OR (t.updated_at = f.updated_at AND t.position_seconds = f.position_seconds AND t.id < f.id))`
	srcJoin := ` FROM play_log f JOIN play_log t ON t.account_id = f.account_id
 AND t.episode_no = f.episode_no AND t.vod_id = ?
 WHERE f.vod_id = ? AND ` + srcLoser
	tgtJoin := ` FROM play_log t JOIN play_log f ON f.account_id = t.account_id
 AND f.episode_no = t.episode_no AND f.vod_id = ?
 WHERE t.vod_id = ? AND ` + tgtLoser
	if err := archiveSelect(ctx, tx, mergeID, `SELECT ?, 'play_log', JSON_OBJECT(
 'id', f.id, 'account_id', f.account_id, 'vod_id', f.vod_id, 'source_index', f.source_index,
 'episode_no', f.episode_no, 'position_seconds', f.position_seconds, 'updated_at', f.updated_at)`+srcJoin,
		target, source); err != nil {
		return err
	}
	if err := archiveSelect(ctx, tx, mergeID, `SELECT ?, 'play_log', JSON_OBJECT(
 'id', t.id, 'account_id', t.account_id, 'vod_id', t.vod_id, 'source_index', t.source_index,
 'episode_no', t.episode_no, 'position_seconds', t.position_seconds, 'updated_at', t.updated_at)`+tgtJoin,
		source, target); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE f`+srcJoin, target, source); err != nil {
		return fmt.Errorf("mysql: 去重播放记录失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE t`+tgtJoin, source, target); err != nil {
		return fmt.Errorf("mysql: 去重播放记录失败: %w", err)
	}
	// updated_at 有 ON UPDATE：显式赋回自身值，避免最近观看排序被合并刷新成当前时刻。
	_, err := tx.ExecContext(ctx,
		"UPDATE play_log SET vod_id = ?, updated_at = updated_at WHERE vod_id = ?", target, source)
	return wrapMoveErr(err, "播放记录")
}

//nolint:dupl // 三类唯一键的胜负条件与 JSON 列不同，抽象只会把条件堆成参数
func mergeUnlocks(ctx context.Context, tx *sql.Tx, mergeID int64, target, source int) error {
	// 同一账号同一集只留一条：created_at 早的保留，并列取 id 小的；两侧都可能输。
	srcLoser := `(f.created_at > t.created_at OR (f.created_at = t.created_at AND f.id > t.id))`
	tgtLoser := `(t.created_at > f.created_at OR (t.created_at = f.created_at AND t.id > f.id))`
	srcJoin := ` FROM episode_unlock f JOIN episode_unlock t
 ON t.account_id = f.account_id AND t.episode_no = f.episode_no AND t.vod_id = ?
 WHERE f.vod_id = ? AND ` + srcLoser
	tgtJoin := ` FROM episode_unlock t JOIN episode_unlock f
 ON f.account_id = t.account_id AND f.episode_no = t.episode_no AND f.vod_id = ?
 WHERE t.vod_id = ? AND ` + tgtLoser
	if err := archiveSelect(ctx, tx, mergeID, `SELECT ?, 'episode_unlock', JSON_OBJECT(
 'id', f.id, 'account_id', f.account_id, 'vod_id', f.vod_id, 'episode_no', f.episode_no,
 'source', f.source, 'created_at', f.created_at)`+srcJoin, target, source); err != nil {
		return err
	}
	if err := archiveSelect(ctx, tx, mergeID, `SELECT ?, 'episode_unlock', JSON_OBJECT(
 'id', t.id, 'account_id', t.account_id, 'vod_id', t.vod_id, 'episode_no', t.episode_no,
 'source', t.source, 'created_at', t.created_at)`+tgtJoin, source, target); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE f`+srcJoin, target, source); err != nil {
		return fmt.Errorf("mysql: 去重解锁记录失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE t`+tgtJoin, source, target); err != nil {
		return fmt.Errorf("mysql: 去重解锁记录失败: %w", err)
	}
	_, err := tx.ExecContext(ctx, "UPDATE episode_unlock SET vod_id = ? WHERE vod_id = ?", target, source)
	return wrapMoveErr(err, "解锁记录")
}

func mergeHomeBlocks(ctx context.Context, tx *sql.Tx, mergeID int64, target, source int) error {
	join := ` FROM home_block_vod f JOIN home_block_vod t
 ON t.block_id = f.block_id AND t.vod_id = ? WHERE f.vod_id = ?`
	if err := archiveSelect(ctx, tx, mergeID, `SELECT ?, 'home_block_vod', JSON_OBJECT(
 'id', f.id, 'block_id', f.block_id, 'vod_id', f.vod_id, 'sort', f.sort)`+join, target, source); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE f`+join, target, source); err != nil {
		return fmt.Errorf("mysql: 去重专区影片失败: %w", err)
	}
	_, err := tx.ExecContext(ctx, "UPDATE home_block_vod SET vod_id = ? WHERE vod_id = ?", target, source)
	return wrapMoveErr(err, "专区影片")
}

func mergeTopicVods(ctx context.Context, tx *sql.Tx, mergeID int64, target, source int) error {
	join := ` FROM topic_vod f JOIN topic_vod t
 ON t.topic_id = f.topic_id AND t.vod_id = ? WHERE f.vod_id = ?`
	if err := archiveSelect(ctx, tx, mergeID, `SELECT ?, 'topic_vod', JSON_OBJECT(
 'id', f.id, 'topic_id', f.topic_id, 'vod_id', f.vod_id, 'sort', f.sort)`+join, target, source); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE f`+join, target, source); err != nil {
		return fmt.Errorf("mysql: 去重专题影片失败: %w", err)
	}
	_, err := tx.ExecContext(ctx, "UPDATE topic_vod SET vod_id = ? WHERE vod_id = ?", target, source)
	return wrapMoveErr(err, "专题影片")
}

func mergeTrailerRows(ctx context.Context, tx *sql.Tx, mergeID int64, target, source int) error {
	if err := archiveSelect(ctx, tx, mergeID, `SELECT ?, 'trailer_cutout', JSON_OBJECT(
 'vod_id', f.vod_id, 'url', f.url, 'source', f.source, 'width', f.width,
 'height', f.height, 'updated_at', f.updated_at)
 FROM trailer_cutout f WHERE f.vod_id = ?
 AND EXISTS(SELECT 1 FROM trailer_cutout t WHERE t.vod_id = ?)`, source, target); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE f FROM trailer_cutout f
 JOIN trailer_cutout t ON t.vod_id = ? WHERE f.vod_id = ?`, target, source); err != nil {
		return fmt.Errorf("mysql: 去重预告抠图失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "UPDATE trailer_cutout SET vod_id = ? WHERE vod_id = ?", target, source); err != nil {
		return fmt.Errorf("mysql: 迁移预告抠图失败: %w", err)
	}
	if err := archiveSelect(ctx, tx, mergeID, `SELECT ?, 'trailer_pick', JSON_OBJECT(
 'vod_id', f.vod_id, 'sort', f.sort, 'created_at', f.created_at)
 FROM trailer_pick f WHERE f.vod_id = ?
 AND EXISTS(SELECT 1 FROM trailer_pick t WHERE t.vod_id = ?)`, source, target); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE f FROM trailer_pick f
 JOIN trailer_pick t ON t.vod_id = ? WHERE f.vod_id = ?`, target, source); err != nil {
		return fmt.Errorf("mysql: 去重预告精选失败: %w", err)
	}
	_, err := tx.ExecContext(ctx, "UPDATE trailer_pick SET vod_id = ? WHERE vod_id = ?", target, source)
	return wrapMoveErr(err, "预告精选")
}

// mergePlayDaily 把每日播放量相加（拆分无法反推，方案已明确不还原）。
func mergePlayDaily(ctx context.Context, tx *sql.Tx, target, source int) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO vod_play_daily (vod_id, day, plays)
 SELECT ?, d.day, d.plays FROM vod_play_daily d WHERE d.vod_id = ?
 ON DUPLICATE KEY UPDATE plays = vod_play_daily.plays + VALUES(plays)`, target, source); err != nil {
		return fmt.Errorf("mysql: 合并每日播放失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM vod_play_daily WHERE vod_id = ?", source); err != nil {
		return fmt.Errorf("mysql: 清理每日播放失败: %w", err)
	}
	return nil
}

func moveFacetTags(ctx context.Context, tx *sql.Tx, target, source int) error {
	if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO vod_facet_tag (dim, val, vod_id)
 SELECT dim, val, ? FROM vod_facet_tag WHERE vod_id = ?`, target, source); err != nil {
		return fmt.Errorf("mysql: 合并筛选标签失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM vod_facet_tag WHERE vod_id = ?", source); err != nil {
		return fmt.Errorf("mysql: 清理筛选标签失败: %w", err)
	}
	return nil
}

func wrapMoveErr(err error, what string) error {
	if err != nil {
		return fmt.Errorf("mysql: 迁移%s失败: %w", what, err)
	}
	return nil
}
