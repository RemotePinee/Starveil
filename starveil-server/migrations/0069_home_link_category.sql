-- 0069_home_link_category.sql
--
-- 快捷入口按分类下发：与 banner / home_block 同口径。
-- 0 = 首页/全局（Web 与 App 推荐页），>0 = App 对应分类 Tab。
-- 历史入口全部落在 0，行为与改动前一致。

ALTER TABLE `home_link`
  ADD COLUMN `category_id` INT UNSIGNED NOT NULL DEFAULT 0 AFTER `url`,
  ADD KEY `idx_category_sort` (`category_id`, `sort`);
