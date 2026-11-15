-- 0013_cron.sql
--
-- 后台可配置的定时任务。
--
-- 之前只有"手动点采集"，会话清理也没人跑。这里把定时任务做成数据：
-- 每行一条任务，cron_expr 用标准 5 段表达式，调度器每分钟扫一次。

CREATE TABLE IF NOT EXISTS `cron_task` (
  `id`          INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `name`        VARCHAR(64)  NOT NULL DEFAULT '',
  `action`      VARCHAR(32)  NOT NULL DEFAULT '' COMMENT 'collect / cleanup / expire_sessions',
  `cron_expr`   VARCHAR(64)  NOT NULL DEFAULT '0 * * * *',
  `params`      VARCHAR(255) NOT NULL DEFAULT '' COMMENT '动作参数，如采集源 id',
  `enabled`     TINYINT(1)   NOT NULL DEFAULT 1,
  `last_run_at` DATETIME(3)  NULL DEFAULT NULL,
  `last_result` VARCHAR(255) NOT NULL DEFAULT '',
  `run_count`   INT UNSIGNED NOT NULL DEFAULT 0,
  `created_at`  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_enabled` (`enabled`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='定时任务';

INSERT IGNORE INTO `cron_task` (`id`, `name`, `action`, `cron_expr`, `params`, `enabled`) VALUES
  (1, '清理过期会话', 'cleanup', '0 4 * * *', '', 1),
  (2, '每 6 小时采集一次', 'collect', '0 */6 * * *', '1', 0);
