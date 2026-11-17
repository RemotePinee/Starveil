-- 0052_reconcile_diff.sql
--
-- 两件事：给主动查单加节流时间戳，给日对账建差异表。
--
-- 一、order.last_checked_at
--   现状是每轮 tick 都把同一批 pending 单重查一遍，单量上来就是白打平台接口
--   （易支付按 IP/商户限频，被打满之后真正的回调丢失反而查不动了）。
--   加这一列之后，repo 侧按 "NULL 或早于 now-5min" 取单，并在取单时就写回
--   本次查单时间：30 分钟的关单窗口内至少还能查 6 次，既够及时，也不会刷爆接口。
--   NULL 表示"从未主动查过"，历史 pending 单因此会在上线后第一轮就被查一次。
--
-- 二、reconcile_diff
--   ReconcilePending 只覆盖"pending 单回调丢失"，看不出另一类更危险的问题：
--   本地已经发了权益、平台却说没付（伪造回调、串单、平台侧数据丢失）。
--   日对账把某一天创建的单逐笔与平台核对，差异落这张表留痕，等人处置：
--
--   kind = missing_paid
--     本地 pending/closed/failed、平台已支付。钱到账但权益没发。
--     处置：人工核对后补发权益；关单单还要判断是否已另行退款，因此不自动补发。
--   kind = amount_mismatch
--     双方都已支付但金额不等（改价、部分支付、串单）。
--     处置：人工核对平台账单，差额走退款或补收；不自动改单、不改金额。
--   kind = platform_unpaid
--     本地 paid（且已发权益）、平台查不到已支付记录。
--     处置：人工追款或回滚权益；最危险的一类，绝不能靠回调自动修复。
--   kind = missing_local（预留）
--     平台有单、本地没有。需要按平台账单反查，当前实现只遍历本地订单，不会产生此值；
--     白名单里保留它，是为了将来接平台账单接口时不用再改筛选逻辑。
--
--   唯一键 uk_order_day_kind(order_no, day, kind) 的理由：
--   对账会被重跑（运维手动触发、进程重启后又跑一次、跨天补跑），
--   没有它同一条差异每天会复制一份，"已处理到哪一条"就无从谈起。
--   按天而不是只按单号：一笔单在不同日子里是不同的事实（今天金额不符、明天还没付清），
--   按天留痕才能看出问题持续了多久。
--
-- 一次性：迁移器按文件版本只执行一次，不需要 IF NOT EXISTS（MySQL 8 的 ADD COLUMN 也不支持）。

ALTER TABLE `order`
  ADD COLUMN `last_checked_at` DATETIME(3) NULL DEFAULT NULL
    COMMENT '最近一次主动查单时间；NULL=从未查过。查单节流用，不参与业务判断'
    AFTER `granted_at`;

-- 按天取单（对账）只按 created_at 划范围，现成的 idx_status_time(status, created_at)
-- 用不上（没有 status 条件，最左前缀失效），不加索引就是每天全表扫一遍订单。
-- 单列索引足够：范围条件是"某天 0 点 ~ 次日 0 点"。
ALTER TABLE `order` ADD KEY `idx_order_created` (`created_at`);

CREATE TABLE IF NOT EXISTS `reconcile_diff` (
  `id`                   BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `order_no`             VARCHAR(32)  NOT NULL COMMENT '本地订单号',
  `kind`                 VARCHAR(32)  NOT NULL COMMENT 'missing_paid/amount_mismatch/platform_unpaid',
  `local_status`         VARCHAR(16)  NOT NULL DEFAULT '' COMMENT '差异发生时本地订单状态',
  `platform_status`      VARCHAR(16)  NOT NULL DEFAULT '' COMMENT 'paid/unpaid',
  `local_amount_cents`   BIGINT       NOT NULL DEFAULT 0 COMMENT '本地订单金额（分）',
  `platform_amount_cents` BIGINT      NOT NULL DEFAULT 0 COMMENT '平台声明金额（分）；0=平台未返回',
  `day`                  DATE         NOT NULL COMMENT '对账归属日（本地订单创建日）',
  `note`                 VARCHAR(255) NOT NULL DEFAULT '' COMMENT '给处置人的一句话说明',
  `created_at`           DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_order_day_kind` (`order_no`, `day`, `kind`),
  KEY `idx_day` (`day`),
  KEY `idx_kind` (`kind`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='支付日对账差异（人工处置依据）';
