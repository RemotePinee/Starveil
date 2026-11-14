-- 0005_content.sql
--
-- 内容主表补齐：分类筛选项、影片的完结/试看/时长/正文、发布时间。
--
-- 背景：旧库 mac_vod 有 90 列，绝大多数是 macCMS 后台模板与采集器自用；
-- 新后端只保留"客户端可见 + 采集必需"的字段，其余不进表。
-- 需要对照时看注释里的旧列名。
--
-- 命名对照：
--   mac_type.type_extend   → category.extend_filter
--   mac_type.type_pic      → category.icon
--   mac_vod.vod_isend      → vod.is_finished
--   mac_vod.vod_trysee     → vod.try_see_seconds
--   mac_vod.vod_score_num  → vod.score_count
--   mac_vod.vod_duration   → vod.duration_seconds
--   mac_vod.vod_content    → vod.content
--   mac_vod.vod_publish_time → vod.published_at
--   mac_vod.vod_time       → vod.source_updated_at（已存在，语义确认）

ALTER TABLE `category`
  ADD COLUMN `extend_filter` TEXT NULL COMMENT '旧 mac_type.type_extend；筛选项定义原文，由 service 解析',
  ADD COLUMN `icon` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '旧 mac_type.type_pic；分类图标';

ALTER TABLE `vod`
  ADD COLUMN `is_finished` TINYINT(1) NOT NULL DEFAULT 0 COMMENT '旧 vod_isend；1=已完结',
  ADD COLUMN `try_see_seconds` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '旧 vod_trysee；0=不限制',
  ADD COLUMN `score_count` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '旧 vod_score_num',
  ADD COLUMN `duration_seconds` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '旧 vod_duration',
  ADD COLUMN `content` TEXT NULL COMMENT '旧 vod_content；详情页正文',
  ADD COLUMN `published_at` DATETIME(3) NULL DEFAULT NULL COMMENT '旧 vod_publish_time';

-- 采集与列表都按「分类 + 状态 + 更新时间」过滤，补一个覆盖索引。
ALTER TABLE `vod`
  ADD KEY `idx_cat_updated` (`category_id`, `status`, `updated_at`);

-- 同名集在不同播放源下允许重复，但同一源内必须唯一（旧库靠写入顺序，新库用约束兜住）。
-- 现有 uk_ep(vod_id, source_index, episode_no) 已满足，这里补一个按源查询的索引。
ALTER TABLE `vod_episode`
  ADD KEY `idx_vod_source` (`vod_id`, `source_index`, `episode_no`);
