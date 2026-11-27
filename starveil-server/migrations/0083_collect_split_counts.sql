-- 0083_collect_split_counts.sql
--
-- 拆清「新增剧数（imported）」与「更新已有剧数（updated）」：
-- 之前 UpsertVod 遇到已存在剧时就地 UPDATE 后仍归入 imported，运营看不到本轮到底新进了几部剧。
-- 同时把旧版二次累加 Bug 留在 collect_job 里的畸高数值按页数归入 updated、imported 置 0。

ALTER TABLE `collect_job`
  ADD COLUMN `updated` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '更新已存在剧数' AFTER `imported`;

UPDATE `collect_job`
   SET `updated` = `pages_done` * 60,
       `imported` = 0
 WHERE `imported` > 1000000
   AND `pages_done` > 0
   AND `imported` > `pages_done` * 200;
