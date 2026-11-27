-- 0087_admin_perf_indexes.sql
--
-- 背景：
--   1) 后台片库按 category_id 或 status 筛选且按 updated_at / created_at 倒序时，
--      现有 idx_vod_pub_* 把 status 放在中间或靠前，单按 category_id 筛选会触发 filesort；
--      同时分类管理统计每个分类的未删影片数需要覆盖 (category_id, deleted_at)。
--   2) 后台地区分布与用户总览统计需要覆盖 (deleted_at, region)。
--
-- 全部采用 MySQL 5.7 兼容语法（升序组合索引，不依赖降序索引特性）。

ALTER TABLE `vod`
  ADD INDEX `idx_vod_admin_cat_updated` (`category_id`, `deleted_at`, `updated_at`, `id`),
  ADD INDEX `idx_vod_admin_cat_created` (`category_id`, `deleted_at`, `created_at`, `id`),
  ADD INDEX `idx_vod_admin_status_updated` (`status`, `deleted_at`, `updated_at`, `id`);

ALTER TABLE `account`
  ADD INDEX `idx_account_deleted_region` (`deleted_at`, `region`);
