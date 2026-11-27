-- 0082_collect_resume.sql
--
-- 生产级断点续采：
--   1. collect_job 持久化入队筛选条件与断点游标（next_page），重试或续采都精确从断点继续；
--   2. collect_checkpoint 按采集源保存当前唯一有效断点：
--        - 采集源被删 → 随源一起删除（接口也 JOIN collect_source 兜底）；
--        - 手动重采 → 覆盖清理旧断点；
--        - 任务完成 → 删除该源断点；
--        - 再次中断 → 覆盖写为最新一次任务的断点。

ALTER TABLE `collect_job`
  ADD COLUMN `page_from`      INT UNSIGNED NOT NULL DEFAULT 1 COMMENT '最初起始页（1起）',
  ADD COLUMN `page_limit`     INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '最初请求页数（0=采全部）',
  ADD COLUMN `next_page`      INT UNSIGNED NOT NULL DEFAULT 1 COMMENT '断点续采游标：下一页要抓的页码',
  ADD COLUMN `recent_hours`   INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '增量时间窗口 h',
  ADD COLUMN `keyword`        VARCHAR(128) NOT NULL DEFAULT '' COMMENT '关键字过滤 wd',
  ADD COLUMN `source_type_id` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '源站分类过滤 t',
  ADD COLUMN `api_type`       TINYINT      NOT NULL DEFAULT 0 COMMENT '接口类型 0自动/1XML/2JSON',
  ADD COLUMN `collect_param`  VARCHAR(255) NOT NULL DEFAULT '' COMMENT '附加请求参数',
  ADD COLUMN `ids_json`       VARCHAR(2000) NOT NULL DEFAULT '' COMMENT '指定采集的影片 id 列表 JSON';

UPDATE `collect_job` SET `next_page` = `pages_done` + 1 WHERE `pages_done` > 0;

CREATE TABLE IF NOT EXISTS `collect_checkpoint` (
  `source_id`  INT UNSIGNED    NOT NULL COMMENT '采集源 id，每个源最多保留一条活跃断点',
  `job_id`     BIGINT UNSIGNED NOT NULL COMMENT '关联 collect_job.id',
  `updated_at` DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`source_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='采集源断点续采槽位';

INSERT IGNORE INTO `collect_checkpoint` (`source_id`, `job_id`)
SELECT j.`source_id`, j.`id`
FROM `collect_job` j
INNER JOIN `collect_source` s ON s.`id` = j.`source_id`
WHERE j.`id` = (SELECT MAX(j2.`id`) FROM `collect_job` j2 WHERE j2.`source_id` = j.`source_id`)
  AND j.`status` IN ('failed', 'canceled')
  AND j.`ids_json` = '';
