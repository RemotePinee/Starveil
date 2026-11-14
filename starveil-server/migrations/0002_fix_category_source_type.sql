-- 0002_fix_category_source_type.sql
--
-- 修正 0001 的缺陷：category.source_type_id 原定义是
--   `VARCHAR(32) NOT NULL DEFAULT ''` + `UNIQUE KEY uk_source_type`
-- 空串在唯一索引里只能出现一次，导致「第二条未绑定资源站分类」插入直接 1062。
--
-- 正确做法：允许 NULL，依赖 MySQL「唯一索引允许多个 NULL」的语义。
-- 未绑定资源站的分类写 NULL；已绑定的写资源站分类 id，仍然保持唯一。

ALTER TABLE `category`
  MODIFY COLUMN `source_type_id` VARCHAR(32) NULL DEFAULT NULL COMMENT '资源站分类 id，绑定用；未绑定为 NULL';
