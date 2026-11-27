-- 采集任务：进度、心跳、取消，以及任务日志。
--
-- 为什么要这些列：原来 collect_job 只在任务**结束**时写一次 imported，
-- 运行期间前端只能读 Redis 里那份 `collect:last` 快照 —— 于是同一个任务
-- 在页面上有两个身份（DB 里 imported=0/running，Redis 里 2119/带错误），
-- 运营看到的"入库 0"和实际入库对不上，也没法判断任务是不是还活着。
--
-- 现在的约定：
--   - 唯一真相是 collect_job 这一行：worker 每翻一页回写 pages_done/imported/skipped，
--     同时刷新 heartbeat_at；进程被 kill 后心跳停，可以被判定为"已中断"。
--   - Redis 只做两件事：排队、传递控制信号（暂停/取消），不再当状态源。
--   - 日志写 collect_log，页面按 job_id 拉，和 DB 状态出自同一次写入。

ALTER TABLE `collect_job`
  MODIFY `status` enum('queued','running','done','failed','canceled') NOT NULL DEFAULT 'queued',
  ADD COLUMN `pages_done` int unsigned NOT NULL DEFAULT 0 COMMENT '已翻页数，运行中每页回写',
  ADD COLUMN `heartbeat_at` datetime(3) NULL COMMENT '最后一次进度回写时间，用于判定中断';

CREATE TABLE IF NOT EXISTS `collect_log` (
  `id`     bigint unsigned NOT NULL AUTO_INCREMENT,
  `job_id` bigint unsigned NOT NULL,
  `at`     datetime(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `level`  varchar(8) NOT NULL DEFAULT 'info',
  `msg`    varchar(500) NOT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_collect_log_job` (`job_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='采集任务日志（与 collect_job 同源）';
