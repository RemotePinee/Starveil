-- 片库表的索引规范：搜索 + 列表两条主链路，按"查询形状"建，不留补丁式单列索引。
--
-- 背景：vod 现有 32 万行且采集在持续增长，两个真实慢点是
--   1) 搜索 `name LIKE '%kw%'`（前置通配符，任何 B+Tree 都用不上）→ 全表扫
--   2) 列表 `deleted_at IS NULL ORDER BY updated_at DESC`（无覆盖索引）→ 排序靠 filesort
--
-- 已有索引的覆盖情况（先看再建，避免重复写放大）：
--   idx_cat_updated      (category_id, status, updated_at)   分类页/筛选排好序
--   idx_deleted_created  (deleted_at, created_at)            入库趋势的区间统计
--   idx_lookup           (deleted_at, hits, status)          热度榜
--   idx_updated          (updated_at)                        单列排序（缺 deleted_at 前缀）
--   uk_source            (source_site_id, source_vod_id)     采集幂等
--
-- 因此这里只补真正缺的两项。

-- 1) 片名搜索：ngram 解析器（MySQL 5.7.6+ / 8.0 内置）。
--    中文按 2 字切分，'仙逆' 这类词可走索引；单字关键词在代码侧回退 LIKE
--    （ngram token 固定 2 字，单字在索引里不存在）。
--    体积约 100~200MB @32 万行，换来的是后台选片与 Web 搜索从"秒级全表扫"变成毫秒级。
ALTER TABLE `vod` ADD FULLTEXT INDEX `ft_vod_name` (`name`) WITH PARSER ngram;

-- 2) 默认列表：deleted_at 等值 + updated_at 排序 + id 兜稳定序。
--    不带 status：列表页可随时切"已发布/下架"，把 status 放进前缀会让
--    "全部状态"这条最常见的查询用不上索引（最左前缀断在第二列）。
ALTER TABLE `vod` ADD INDEX `idx_vod_list` (`deleted_at`, `updated_at`, `id`);
