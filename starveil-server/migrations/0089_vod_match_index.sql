-- 0089_vod_match_index.sql
--
-- 采集匹配要按「归一化片名 + 年份」找候选。vod 有 32 万行，name 上没有任何索引，
-- 直接 LOWER(TRIM(name)) 比较等于每次采集全表扫，采集吞吐会被这一条查询拖死。
--
-- 归一规则刻意只做「去半角/全角空格 + lower + trim」：
--   · 必须是确定性函数，才能进 STORED 生成列并被索引；
--   · 繁简、标点、季集后缀的归一需要应用层规则与回填，另开一步，
--     这一步先把「同源站常见的大小写/空格差异」吃掉。
-- 生成列与 Go 侧 normalizedName 必须保持同一口径（改一处必须改另一处）。
--
-- 代价：加 STORED 生成列会让 32 万行重建一次（维护窗口执行），之后写入自动维护。
-- 回滚：ALTER TABLE vod DROP INDEX idx_vod_name_norm, DROP COLUMN name_norm;
ALTER TABLE `vod`
  ADD COLUMN `name_norm` VARCHAR(128)
    GENERATED ALWAYS AS (LOWER(TRIM(REPLACE(REPLACE(`name`, ' ', ''), '　', '')))) STORED
    COMMENT '匹配用归一化片名：去半/全角空格 + lower；只读' AFTER `name`,
  ADD KEY `idx_vod_name_norm` (`name_norm`, `year`);
