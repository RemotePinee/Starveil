-- 0092_line_feedback.sql
--
-- 客户端播放失败上报：同一集在同一线路上连续失败到阈值后置 broken，
-- 详情/播放接口下次就不会再优先下发这条坏线路。
--
-- 只加列、不改已有状态：采集下次写入会按源站数据把 status 拉回 ready。
ALTER TABLE `vod_episode`
  ADD COLUMN `fail_count` INT UNSIGNED NOT NULL DEFAULT 0
    COMMENT '客户端上报的连续失败次数；达到阈值置 broken' AFTER `status`,
  ADD COLUMN `last_fail_at` DATETIME(3) NULL DEFAULT NULL
    COMMENT '最近一次失败上报时间' AFTER `fail_count`;

-- 回滚：ALTER TABLE vod_episode DROP COLUMN last_fail_at, DROP COLUMN fail_count;
