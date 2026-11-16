-- 0042_danmaku_hardening.sql
--
-- 弹幕写入的四个加固：幂等、来源 IP、按集取数索引、举报计数字段。
--
-- 背景：客户端 OkHttp 开了 retryOnConnectionFailure，发送按钮也没有 in-flight
-- 保护，弱网或连点会重复入库；danmaku_ip 是 INT UNSIGNED 装不下 IPv6 且从没被写过；
-- 按集取弹幕只能扫 idx_vod_ep 再 filesort。

-- 1) 幂等键 --------------------------------------------------------------
--
-- client_msg_id 由客户端生成（UUID）。用生成列 + 唯一索引而不是直接
-- UNIQUE(user_id, client_msg_id)：
--   · 老行没有 client_msg_id，默认空串，多行会互相冲突；
--   · 匿名行 user_id = 0 也不该参与去重。
-- 生成列在「不该去重」时取 NULL，MySQL 唯一索引允许多个 NULL。
ALTER TABLE `danmaku`
  ADD COLUMN `client_msg_id` CHAR(36) NOT NULL DEFAULT ''
    COMMENT '客户端生成的幂等键（UUID），空表示老数据/不参与去重'
    AFTER `danmaku_text`;

ALTER TABLE `danmaku`
  ADD COLUMN `dedupe_key` VARCHAR(36)
    GENERATED ALWAYS AS (
      IF(`client_msg_id` = '' OR `user_id` = 0, NULL, `client_msg_id`)
    ) STORED
    COMMENT '仅用于唯一索引：无幂等键或匿名时取 NULL';

ALTER TABLE `danmaku`
  ADD UNIQUE KEY `uk_danmaku_dedupe` (`user_id`, `dedupe_key`);

-- 2) 来源 IP -------------------------------------------------------------
--
-- INT UNSIGNED 装不下 IPv6，且改类型不丢数据：列里全是 0（从未写入过）。
ALTER TABLE `danmaku`
  MODIFY COLUMN `danmaku_ip` VARCHAR(45) NOT NULL DEFAULT ''
    COMMENT '发送方 IP，IPv4/IPv6 都能装（45 = IPv6 最长文本表示）';

-- 3) 按集取数索引 --------------------------------------------------------
--
-- 查询形状是 WHERE vod_id=? AND vod_sid=? AND vod_nid=?
--              ORDER BY danmaku_time, danmaku_id。
-- 之前的 idx_vod_ep 只给过滤不给顺序，每次都要 filesort 整集候选行。
ALTER TABLE `danmaku`
  ADD KEY `idx_danmaku_ep_timeline` (`vod_id`, `vod_sid`, `vod_nid`, `danmaku_time`, `danmaku_id`);

-- 4) 举报计数 ------------------------------------------------------------
--
-- danmaku_report 列早就存在，但没有任何读写路径。与其留一个「看起来有功能」
-- 的空列，不如补上最小的可运营字段：举报次数 + 最近举报时间。
-- 客户端举报接口与后台按举报排序是后续工作，这里先把数据位置备好。
ALTER TABLE `danmaku`
  ADD COLUMN `report_count` INT UNSIGNED NOT NULL DEFAULT 0
    COMMENT '被举报次数，后台可按它排序清理'
    AFTER `danmaku_report`,
  ADD COLUMN `report_at` DATETIME(3) NULL
    COMMENT '最近一次被举报的时间'
    AFTER `report_count`;
