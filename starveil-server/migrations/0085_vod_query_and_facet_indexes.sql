-- 0085_vod_query_and_facet_indexes.sql
--
-- 背景：vod 约 32 万行且持续增长，0084 加了 idx_vod_list(deleted_at, updated_at, id) 但：
--   1) 前台所有查询都带 status='published' AND deleted_at IS NULL，idx_vod_list 缺 status 与
--      category_id，导致 COUNT(*) 与多分类(短剧 type_ids)/排除分类(NOT IN) 仍回表扫描；
--   2) 缺 score 排序索引，by=score 触发全表 filesort；
--   3) 地区/年份/题材/语言筛选依赖 TEXT 列上的 JSON_CONTAINS，无法走 B+Tree。
--
-- 因此：
--   1) 补齐以 (status, deleted_at) 为前缀的列表/计数/排序/分类覆盖索引；
--   2) 新增规范化倒排索引表 vod_facet_tag (dim, val, vod_id)，让多值筛选与维度聚合从全表扫降到毫秒级。

ALTER TABLE `vod`
  ADD INDEX `idx_vod_pub_cat` (`status`, `deleted_at`, `category_id`, `id`),
  ADD INDEX `idx_vod_pub_updated` (`status`, `deleted_at`, `updated_at`, `id`, `category_id`),
  ADD INDEX `idx_vod_pub_cat_updated` (`category_id`, `status`, `deleted_at`, `updated_at`, `id`),
  ADD INDEX `idx_vod_pub_hits` (`status`, `deleted_at`, `hits`, `id`, `category_id`),
  ADD INDEX `idx_vod_pub_score` (`status`, `deleted_at`, `score`, `hits`, `id`, `category_id`);

CREATE TABLE IF NOT EXISTS `vod_facet_tag` (
  `dim`    TINYINT UNSIGNED NOT NULL COMMENT '1=area, 2=year, 3=class, 4=lang',
  `val`    VARCHAR(32) COLLATE utf8mb4_unicode_ci NOT NULL,
  `vod_id` INT UNSIGNED NOT NULL,
  PRIMARY KEY (`dim`, `val`, `vod_id`),
  KEY `idx_vod_dim` (`vod_id`, `dim`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='影片多值筛选倒排索引';
