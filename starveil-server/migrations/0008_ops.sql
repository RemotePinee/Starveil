-- 0008_ops.sql
--
-- 运营域：专题、直播、消息推送、版本、评论/留言/弹幕、广告会话、剧集解锁。
--
-- 命名对照（旧表 → 本库）：
--   cuican_topic        → topic
--   cuican_topic_vod    → topic_vod
--   cuican_zhibo        → live
--   cuican_zhibo_group  → live_group
--   cuican_message      → message
--   cuican_message_read → message_read
--   cuican_app_version  → app_version
--   cuican_comment      → comment
--   cuican_gbook        → gbook
--   cuican_danmu        → danmaku
--   cuican_ad_session   → ad_session
--   cuican_shortplay_unlock → shortplay_unlock
--
-- 约定沿用：主键 id、外键 <实体>_id、状态枚举、时间 DATETIME(3)、不加外键。

CREATE TABLE IF NOT EXISTS `topic` (
  `id`         INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `title`      VARCHAR(100) NOT NULL DEFAULT '',
  `subtitle`   VARCHAR(200) NOT NULL DEFAULT '',
  `cover`      VARCHAR(255) NOT NULL DEFAULT '',
  `blurb`      VARCHAR(1024) NOT NULL DEFAULT '',
  `sort`       INT          NOT NULL DEFAULT 0,
  `status`     ENUM('draft','published','offline') NOT NULL DEFAULT 'published',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_status_sort` (`status`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='专题';

CREATE TABLE IF NOT EXISTS `topic_vod` (
  `id`       BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `topic_id` INT UNSIGNED NOT NULL,
  `vod_id`   INT UNSIGNED NOT NULL,
  `sort`     INT          NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_topic_vod` (`topic_id`, `vod_id`),
  KEY `idx_topic_sort` (`topic_id`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='专题影片（有序）';

CREATE TABLE IF NOT EXISTS `live_group` (
  `id`     INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `name`   VARCHAR(64)  NOT NULL DEFAULT '',
  `sort`   INT          NOT NULL DEFAULT 0,
  `status` ENUM('draft','published','offline') NOT NULL DEFAULT 'published',
  PRIMARY KEY (`id`),
  KEY `idx_status_sort` (`status`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='直播分组';

CREATE TABLE IF NOT EXISTS `live` (
  `id`         INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `group_id`   INT UNSIGNED NOT NULL DEFAULT 0,
  `name`       VARCHAR(100) NOT NULL DEFAULT '',
  `cover`      VARCHAR(255) NOT NULL DEFAULT '',
  `url`        VARCHAR(1024) NOT NULL DEFAULT '',
  `epg_url`    VARCHAR(1024) NOT NULL DEFAULT '',
  `sort`       INT          NOT NULL DEFAULT 0,
  `status`     ENUM('draft','published','offline') NOT NULL DEFAULT 'published',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_group_sort` (`group_id`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='直播源';

CREATE TABLE IF NOT EXISTS `message` (
  `id`         INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `title`      VARCHAR(100) NOT NULL DEFAULT '',
  `content`    TEXT         NULL,
  `kind`       ENUM('notice','push','system') NOT NULL DEFAULT 'notice',
  `link_type`  VARCHAR(16)  NOT NULL DEFAULT '' COMMENT 'url/vod/topic',
  `link_id`    INT UNSIGNED NOT NULL DEFAULT 0,
  `link_url`   VARCHAR(255) NOT NULL DEFAULT '',
  `published_at` DATETIME(3) NULL DEFAULT NULL,
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_kind_time` (`kind`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='站内消息/推送';

CREATE TABLE IF NOT EXISTS `message_read` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `message_id` INT UNSIGNED NOT NULL,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `read_at`    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_msg_account` (`message_id`, `account_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='消息已读';

CREATE TABLE IF NOT EXISTS `app_version` (
  `id`         INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `platform`   ENUM('android','ios') NOT NULL DEFAULT 'android',
  `version`    VARCHAR(32)  NOT NULL DEFAULT '',
  `build`      INT          NOT NULL DEFAULT 0,
  `url`        VARCHAR(512) NOT NULL DEFAULT '',
  `changelog`  TEXT         NULL,
  `force`      TINYINT(1)   NOT NULL DEFAULT 0,
  `gray`       TINYINT UNSIGNED NOT NULL DEFAULT 100 COMMENT '灰度百分比',
  `status`     ENUM('draft','published','offline') NOT NULL DEFAULT 'published',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_platform_build` (`platform`, `build`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='版本下发';

CREATE TABLE IF NOT EXISTS `comment` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `vod_id`     INT UNSIGNED NOT NULL,
  `account_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `content`    VARCHAR(1000) NOT NULL DEFAULT '',
  `status`     ENUM('pending','published','rejected') NOT NULL DEFAULT 'published',
  `ip`         VARCHAR(45)  NOT NULL DEFAULT '',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_vod_time` (`vod_id`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='评论';

CREATE TABLE IF NOT EXISTS `gbook` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `content`    VARCHAR(300) NOT NULL DEFAULT '',
  `status`     ENUM('pending','published','rejected') NOT NULL DEFAULT 'pending',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_status_time` (`status`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='留言';

CREATE TABLE IF NOT EXISTS `danmaku` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `vod_id`     INT UNSIGNED NOT NULL,
  `episode_no` INT UNSIGNED NOT NULL DEFAULT 0,
  `account_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `content`    VARCHAR(200) NOT NULL DEFAULT '',
  `at_second`  INT UNSIGNED NOT NULL DEFAULT 0,
  `color`      VARCHAR(16)  NOT NULL DEFAULT '',
  `status`     ENUM('pending','published','rejected') NOT NULL DEFAULT 'published',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_vod_ep` (`vod_id`, `episode_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='弹幕';

CREATE TABLE IF NOT EXISTS `ad_session` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `token`      CHAR(64)     NOT NULL COMMENT '一次性会话令牌',
  `account_id` BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `vod_id`     INT UNSIGNED NOT NULL DEFAULT 0,
  `episode_no` INT UNSIGNED NOT NULL DEFAULT 0,
  `slot`       VARCHAR(32)  NOT NULL DEFAULT '',
  `unlocked`   TINYINT(1)   NOT NULL DEFAULT 0,
  `expires_at` DATETIME(3)  NOT NULL,
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_token` (`token`),
  KEY `idx_expires` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='广告解锁会话';

CREATE TABLE IF NOT EXISTS `shortplay_unlock` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `vod_id`     INT UNSIGNED NOT NULL,
  `episode_no` INT UNSIGNED NOT NULL,
  `source`     ENUM('ad','points','vip','card') NOT NULL DEFAULT 'ad',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_account_ep` (`account_id`, `vod_id`, `episode_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='剧集解锁记录';

-- 专题/直播/消息的后台列表都要按"状态 + 排序 + 时间"翻页
ALTER TABLE `topic` ADD KEY `idx_updated` (`updated_at`);
ALTER TABLE `live` ADD KEY `idx_updated` (`updated_at`);
ALTER TABLE `message` ADD KEY `idx_published` (`published_at`);
