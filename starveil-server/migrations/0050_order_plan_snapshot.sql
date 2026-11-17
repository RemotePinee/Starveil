-- 0050_order_plan_snapshot.sql
--
-- 订单上记录「买的是哪个套餐、买了多少天」。
--
-- 为什么必须把套餐快照落到订单上，而不是结算时按 plan 字符串或现价反推：
--   1. 改价：member_plan.price_yuan 是后台随时能改的。订单金额在建单那一刻就定死在
--      amount_cents 里，如果权益时长还按"现在的套餐"重算，运营调一次价就会把
--      未结算的历史订单按新套餐发权益；反过来，按现价去校验历史单的金额则会直接错账。
--   2. 非整月时长：7 天体验卡、90 天季卡这种 days 才是真实时长，period（day/week/
--      month/year）表达不了。旧逻辑按 MonthsOf(period) 推月，体验卡会被抹成 1 个月
--      （30 天），等于多送 23 天。
--   3. 套餐会被删：后台删掉某个套餐后，用它的老订单仍要能结算，订单自己必须留得下
--      group_id / period / days，不能回头再去 member_plan 查。
--
-- plan_id = 0 且 days = 0 表示改版前的老订单：结算时回退成按 plan 字符串推月
-- （MonthsOf(plan) * 30 天），不回填历史数据，也不改历史单的语义。
--
-- 一次性：迁移器按文件版本只执行一次，所以不需要 IF NOT EXISTS
-- （MySQL 8 的 ADD COLUMN 也不支持它）；列带默认值，改版后新增的写入方不必回填。
ALTER TABLE `order`
  ADD COLUMN `plan_id` INT UNSIGNED NOT NULL DEFAULT 0
    COMMENT 'member_plan.id；0=改版前的老订单' AFTER `plan`,
  ADD COLUMN `days` INT UNSIGNED NOT NULL DEFAULT 0
    COMMENT '本次购买天数（来自套餐），0=按 plan 字符串推月' AFTER `plan_id`;
