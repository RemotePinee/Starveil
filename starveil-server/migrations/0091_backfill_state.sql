-- 0091_backfill_state.sql
--
-- 回填断点：存量回填按 vod id 区间分批跑，进程被杀/发布窗口结束时能从上次位置继续，
-- 不靠“重跑全量”赌幂等。一个 phase 一行。
CREATE TABLE IF NOT EXISTS `backfill_state` (
  `name`       VARCHAR(64) NOT NULL COMMENT '阶段名，如 vod_source / vod_line',
  `cursor`     BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '已处理到的 vod id',
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='存量回填断点';
