-- 0081_overview_created_at_idx.sql
--
-- 为什么加：概览页（overview / overview/trend）和最近入库榜（vods/list?sort=created）
-- 在 vod ~30 万、vod_episode ~1100 万规模下会退化成全表扫，触发 15 秒请求超时（500）：
--   - vod(deleted_at, created_at)：覆盖 vod_total / vod_today / 趋势统计，
--     同时让 WHERE deleted_at IS NULL ORDER BY created_at DESC, id DESC LIMIT 10 走索引倒序。
--   - vod_episode(created_at)：覆盖剧集按日入库区间统计，避免千万级行全表扫。

ALTER TABLE `vod` ADD KEY `idx_deleted_created` (`deleted_at`, `created_at`);

ALTER TABLE `vod_episode` ADD KEY `idx_ep_created` (`created_at`);
