-- 0051_refund.sql
--
-- 退款单：把「这张订单退过钱没有」变成库里的唯一事实。
--
-- 为什么要单独一张表，而不是只把 order.status 改成 refunded：
--   1. 退款是一个**有过程**的动作（请求 → 平台受理 / 平台不支持 → 人工确认），
--      order.status 只有终态，中间态无处安放；退款挂起时运营需要看到"这张单
--      在等人工退"，而不是笼统的 paid。
--   2. 退款要留证据：谁点的、为什么退、平台回了什么原话。这些字段不属于订单。
--   3. 退款号要能作为我们自己的幂等键（platform 侧对 refund 的支持版本不一，
--      有的只认 out_trade_no + money，我们必须自己保证不会重复扣权益）。
--
-- 为什么一张单只允许退一次（uk_order_no）：
--   当前语义是**全额退款**，金额恒等于订单金额。多次部分退需要额外的
--   "已退金额累计"与"剩余可退金额"两个约束，且权益回退也要按比例折算
--   （days × 已退金额 / 订单金额），否则用户能靠部分退反复多退或少扣。
--   在这些约束落地之前放行第二次退款，等于允许一张单把会员天数扣成负数或
--   重复扣减——宁可让运营改一次数据，也不让账自动错。
--
-- 后续要支持部分退，需要改这些地方（不是只删唯一索引）：
--   1. 本表去掉 uk_order_no，改成 KEY idx_order_no(order_no)，
--      并加 `refunded_cents` 累计列（或按 order_no 求和）；
--   2. 加 CHECK / 应用层校验：SUM(amount_cents WHERE status='success') <= order.amount_cents；
--   3. RevokeMembershipTx 改成按比例回退：ROUND(days * amount_cents / order.amount_cents)，
--      并且最后一次退款把剩余天数一次扣完，避免四舍五入漏账；
--   4. 退款单号作为平台侧幂等键的语义不变，仍由我们生成。
--
-- 排序规则必须显式写死为 utf8mb4_unicode_ci：0034_collation 把全部业务表统一到了
-- 这个规则，而本表是它之后新增的，不在那份固定清单里。MySQL 8 的服务器默认是
-- utf8mb4_0900_ai_ci，只写 CHARSET 的话 refund.order_no 与 order.order_no
-- 一比较就报 “Illegal mix of collations”，退款列表的 JOIN 直接 500。
-- （这条是接真库跑迁移时炸出来的，编译与单测都看不见。）
--
-- status 的四个值：
--   requested  —— 刚建单，还没联系平台（或即将联系）
--   processing —— 平台不支持线上退款 / 请求没落地，等运营在商户后台手动退后确认
--   success    —— 钱已退（平台受理成功，或运营确认已手动退），权益已回退
--   failed     —— 平台明确拒绝（余额不足、订单不可退），需要人工判断后重新确认
-- 只有 success 是终态；requested/processing/failed 都可以被「人工确认」推进到 success。
CREATE TABLE IF NOT EXISTS `refund` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `order_no`     VARCHAR(32)  NOT NULL COMMENT '业务单号（order.order_no）',
  `refund_no`    VARCHAR(64)  NOT NULL COMMENT '退款单号，我方生成；同时是本地幂等键',
  `amount_cents` BIGINT       NOT NULL DEFAULT 0 COMMENT '退款金额（分）；当前恒等于订单金额',
  `reason`       VARCHAR(255) NOT NULL DEFAULT '' COMMENT '退款原因（运营填写）',
  `status`       ENUM('requested','processing','success','failed') NOT NULL DEFAULT 'requested',
  `operator`     VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '后台操作人：admin:<id>，取不到会话时为空',
  `platform_msg` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '平台原话 / 失败原因，保留原文便于对账',
  `created_at`   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at`   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  -- 一张单只能退一次（当前不支持多次部分退），理由见文件头。
  UNIQUE KEY `uk_order_no` (`order_no`),
  UNIQUE KEY `uk_refund_no` (`refund_no`),
  -- 后台按状态筛「待人工确认」的退款，按时间倒序翻页。
  KEY `idx_status_time` (`status`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='退款单';
