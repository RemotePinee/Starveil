-- 0093_douban_id.sql
--
-- 豆瓣条目 id：源站给了就存，采集匹配时优先用它做跨源身份判定。
--
-- 可空：多数苹果CMS 采集出口不带这个字段；只有 id > 0 才参与匹配。
ALTER TABLE `vod`
  ADD COLUMN `douban_id` INT UNSIGNED NULL DEFAULT NULL
    COMMENT '豆瓣条目 id；采集源提供时用于跨源身份匹配' AFTER `source_vod_id`,
  ADD KEY `idx_vod_douban` (`douban_id`);

-- 回滚：ALTER TABLE vod DROP INDEX idx_vod_douban, DROP COLUMN douban_id;
