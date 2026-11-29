-- 0090_vod_merge_ref.sql
--
-- 合并时被唯一键挤掉、必须删除的冲突行，拆分会话要按它们还原。
--
-- 为什么只存被删除的行：搬运行（vod_id 改了但不删）可以用 vod_merge_log.sid_map
-- 与 merge_id 追回；把 14 张表的全量行都存进档，日志会膨胀到不可用，而且
-- 拆回时也不该把「合并后新建的播放记录」判给某一方。
--
-- row_json 存整行快照（JSON_OBJECT 逐列构造，5.7 支持）。拆分时按 merge_id 取回，
-- 按原 vod_id 插回源作品；存活行不动。
CREATE TABLE IF NOT EXISTS `vod_merge_ref` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `merge_id`   BIGINT UNSIGNED NOT NULL COMMENT 'vod_merge_log.id',
  `table_name` VARCHAR(32)     NOT NULL COMMENT '被删行所属表',
  `row_json`   JSON            NOT NULL COMMENT '整行快照，拆分时插回源作品',
  `created_at` DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_merge` (`merge_id`),
  KEY `idx_table` (`table_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='合并时删除的冲突行存档';

-- 回滚：DROP TABLE vod_merge_ref;
