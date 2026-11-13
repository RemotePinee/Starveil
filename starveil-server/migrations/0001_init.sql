-- 0001_init.sql
-- 内容域最小可用表：分类、影片、剧集。
--
-- 约定（与 docs/server-plan.md 第 4 节一致）：
-- - 时间统一 UTC DATETIME(3)；金额用 DECIMAL（本表暂无金额）。
-- - 软删统一 deleted_at，查询一律带 `deleted_at IS NULL`。
-- - 不加外键：采集侧会先写片后补集，FK 会让"半成品数据"写不进去；
--   引用完整性由 service 层保证，这里只建索引。

CREATE TABLE IF NOT EXISTS `category` (
  `id`             INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `parent_id`      INT UNSIGNED NOT NULL DEFAULT 0,
  `name`           VARCHAR(64)  NOT NULL DEFAULT '',
  `sort`           INT          NOT NULL DEFAULT 0,
  `source_type_id` VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '资源站分类 id，绑定用',
  `created_at`     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at`     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_parent` (`parent_id`),
  UNIQUE KEY `uk_source_type` (`source_type_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='分类树';

CREATE TABLE IF NOT EXISTS `vod` (
  `id`                INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `name`              VARCHAR(128) NOT NULL DEFAULT '',
  `sub_name`          VARCHAR(128) NOT NULL DEFAULT '',
  `category_id`       INT UNSIGNED NOT NULL DEFAULT 0,
  `class`             VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '扩展分类名（客户端 class 参数）',
  `area`              VARCHAR(32)  NOT NULL DEFAULT '',
  `year`              VARCHAR(8)   NOT NULL DEFAULT '',
  `lang`              VARCHAR(32)  NOT NULL DEFAULT '',
  `remarks`           VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '更新至 N 集 / 已完结',
  `serial`            VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '当前集数，非空视为未完结',
  `poster`            VARCHAR(512) NOT NULL DEFAULT '',
  `blurb`             VARCHAR(1024) NOT NULL DEFAULT '',
  `actor`             VARCHAR(255) NOT NULL DEFAULT '',
  `director`          VARCHAR(255) NOT NULL DEFAULT '',
  `score`             DECIMAL(4,1) NOT NULL DEFAULT 0.0,
  `hits`              BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `status`            ENUM('draft','published','offline') NOT NULL DEFAULT 'draft',
  `source_site_id`    INT UNSIGNED NOT NULL DEFAULT 0,
  `source_vod_id`     VARCHAR(64)  NOT NULL DEFAULT '',
  `source_updated_at` DATETIME(3)  NULL DEFAULT NULL,
  `created_at`        DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at`        DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `deleted_at`        DATETIME(3)  NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_cat_status` (`category_id`, `status`, `deleted_at`),
  KEY `idx_lookup` (`status`, `deleted_at`, `hits`),
  KEY `idx_updated` (`updated_at`),
  UNIQUE KEY `uk_source` (`source_site_id`, `source_vod_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='影片';

CREATE TABLE IF NOT EXISTS `vod_episode` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `vod_id`       INT UNSIGNED NOT NULL,
  `source_index` TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '第几个播放源，对应客户端 sid',
  `episode_no`   INT UNSIGNED NOT NULL,
  `title`        VARCHAR(128) NOT NULL DEFAULT '',
  `url`          VARCHAR(1024) NOT NULL DEFAULT '',
  `source_name`  VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '播放源名，对应客户端 from',
  `encrypted`    TINYINT(1)   NOT NULL DEFAULT 0,
  `status`       ENUM('ready','pending','broken') NOT NULL DEFAULT 'ready',
  `created_at`   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_ep` (`vod_id`, `source_index`, `episode_no`),
  KEY `idx_vod` (`vod_id`, `source_index`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='剧集';
