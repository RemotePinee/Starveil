-- 0045_collect_job_skipped.sql
--
-- 采集历史记录「跳过」条数。
--
-- 之前只有 imported：运营看到「入库 33」会以为整批都进去了，
-- 实际可能因为分类未绑定被跳过了两千条——worker 里 skipped 一直在统计，
-- 只是没有落到历史表，也没有展示出来。
--
-- 跳过与失败是两件事，所以并列存：
--   imported  成功入库
--   skipped   因分类未绑定被规则拒绝（不是故障，绑完分类重采即可）
--   error     任务级错误，整批没跑成

ALTER TABLE `collect_job`
  ADD COLUMN `skipped` INT UNSIGNED NOT NULL DEFAULT 0
    COMMENT '因分类未绑定被跳过的条数'
    AFTER `imported`;
