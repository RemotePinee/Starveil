-- 0058_reconcile_run.sql
--
-- 日对账的断点表：`day` 是对账归属日（本地时间的"昨天"），`cursor` 是已核到的 order.id。
--
-- 为什么 cursor 必须落库：
-- 断点原来只活在调度器进程内（schedule.Runner.dayRun.cursor）。跑到一半重启，下一次
-- tick 从当天第一条重来——重跑本身是幂等的（reconcile_diff 的 uk_order_day_kind 挡住
-- 重复差异），但代价是把最多 2000 单的平台查单接口**再打一遍**。平台按商户/IP 限频，
-- 配额被自己吃掉之后的表现是"日对账失败"，日志里只有一句 Warn，看不出起因是重启
-- 而不是平台故障。落库之后重启只是带着 cursor 接着往下走，平台调用次数与"没重启"一致。
--
-- 为什么 done 可以只在内存（这里仍然落，但丢了也不致命）：
-- 最坏情况是"核完之后重启"，那一天会再核一遍。重跑不写新的差异（唯一键幂等），
-- 只是一次多余的全量查询；而 cursor 丢掉会退化成"每次都从第一条重来"，伤的是限流配额。
-- 两者代价不对称，所以为 cursor 建表，done 只是"顺手"落在同一行的同一次更新里——不额外
-- 付一次写，却能让彻底核完的那一天在重启之后也直接跳过。
--
-- 为什么不复用 reconcile_diff 汇总出进度：那张表只记录"对不上的单"，对得上的单一行都没有，
-- 从它推不出游标；也没有"已完成"这个状态（0 条差异的一天与没跑过的一天长得一模一样）。
--
-- 为什么显式写 COLLATE：0034 已经把全部业务表钉在 utf8mb4_unicode_ci（5.7 上没有
-- 0900_ai_ci，unicode_ci 是唯一能同时跑 5.7/8.0 的选择，详见 0034 与 0057 的文件头）。
-- 不写 COLLATE 时排序规则取服务器默认值：8.0 上是 0900_ai_ci，这张表将来若拿 day 去
-- JOIN 任何按 unicode_ci 建的表，MySQL 直接报 1267 Illegal mix of collations；
-- 5.7 上又是 general_ci，同一份 SQL 在两台机器上语义不同。本表只有一个字符列，
-- 但约定是"新建表一律显式写全字符集与排序规则"，例外只会在某次 JOIN 上突然炸出来。
--
-- 只有 PRIMARY KEY(day)：一天一行，"跑到哪了"是个可覆盖的当前值，不是事件流。
-- 没有 created_at 也是这个原因——历史在 updated_at 上（最后动过的那一刻）。
--
-- 只前向。回退需要再写一个 DROP TABLE 的迁移。

CREATE TABLE `reconcile_run` (
  `day` DATE NOT NULL COMMENT '对账归属日',
  `cursor` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '已核到的 order.id 上限（续跑游标）',
  `done` TINYINT(1) NOT NULL DEFAULT 0,
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`day`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
