-- 0086_vod_rank_covering_index.sql
--
-- 背景：vod_play_daily 为空或不足时，分类榜单兜底需要按 hits > score > year > id 倒序取每组前 N 部；
-- 原 idx_vod_pub_cat(status, deleted_at, category_id, id) 只支持按 id 倒序，新增 (category_id, status, deleted_at, hits, score, year, id)
-- 复合索引让每个子分类分支直接走索引尾部扫描，消除全分类 filesort。

ALTER TABLE `vod`
  ADD INDEX `idx_vod_cat_rank` (`category_id`, `status`, `deleted_at`, `hits`, `score`, `year`, `id`);
