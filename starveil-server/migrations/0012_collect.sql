-- 0012_collect.sql
--
-- 采集源与任务历史。
--
-- 线上 macCMS 用 `mac_api` 存资源站（api_url / api_name / api_type / api_mid ...），
-- 后台采集页从它取源；新后端自建 collect_source 对齐同一套字段，
-- 并新增 collect_job 存每次任务的结果（Redis 只存运行时状态，历史要落库）。

CREATE TABLE IF NOT EXISTS `collect_source` (
  `id`         INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `name`       VARCHAR(64)  NOT NULL DEFAULT '',
  `api_url`    VARCHAR(255) NOT NULL DEFAULT '' COMMENT '资源站根地址，不带 /api.php',
  `api_type`   TINYINT(1)   NOT NULL DEFAULT 1 COMMENT '1 json / 2 xml（当前只实现 json）',
  `api_mid`    TINYINT(1)   NOT NULL DEFAULT 1 COMMENT '1 仅列表 / 2 含播放地址',
  `sort`       INT          NOT NULL DEFAULT 0,
  `status`     ENUM('published','offline') NOT NULL DEFAULT 'published',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_status_sort` (`status`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='采集源（对齐 mac_api）';

CREATE TABLE IF NOT EXISTS `collect_job` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `source_id`   INT UNSIGNED NOT NULL DEFAULT 0,
  `source_url`  VARCHAR(255) NOT NULL DEFAULT '',
  `pages`       INT UNSIGNED NOT NULL DEFAULT 1,
  `imported`    INT UNSIGNED NOT NULL DEFAULT 0,
  `attempts`    TINYINT UNSIGNED NOT NULL DEFAULT 0,
  `status`      ENUM('queued','running','done','failed') NOT NULL DEFAULT 'queued',
  `error`       VARCHAR(500) NOT NULL DEFAULT '',
  `started_at`  DATETIME(3) NULL DEFAULT NULL,
  `finished_at` DATETIME(3) NULL DEFAULT NULL,
  `created_at`  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_status_time` (`status`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='采集任务历史';

INSERT IGNORE INTO `collect_source` (`id`, `name`, `api_url`, `sort`, `status`)
VALUES (1, '示例资源站', 'https://example.com', 1, 'offline');
