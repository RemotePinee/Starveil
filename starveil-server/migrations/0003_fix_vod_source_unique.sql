-- 0003_fix_vod_source_unique.sql
--
-- 与 0002 同类的缺陷：vod.source_vod_id 原为 `NOT NULL DEFAULT ''`，
-- 配合 `UNIQUE KEY uk_source (source_site_id, source_vod_id)` 后，
-- 所有「手工录入 / 尚未绑定资源站」的影片都会撞上 (0, '') 这条唯一键。
--
-- 改法：允许 NULL。绑定资源站时写真实 source_vod_id，唯一性照旧；
-- 未绑定时写 NULL，MySQL 的唯一索引允许多个 NULL。

ALTER TABLE `vod`
  MODIFY COLUMN `source_vod_id` VARCHAR(64) NULL DEFAULT NULL COMMENT '资源站影片 id；未绑定为 NULL';
