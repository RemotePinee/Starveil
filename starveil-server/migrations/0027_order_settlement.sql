-- 0027_order_settlement.sql
--
-- 为什么改：
--   1. 「标记已支付」与「发放权益」原来是两次独立提交：MarkOrderPaid 提交成功后
--      GrantMembership 失败，就是"钱收了会员没发"，而平台重试会落在 duplicate 分支直接
--      回 success，权益永久丢失。加 granted_at 让这种单可被查出来并补偿
--      （status='paid' AND granted_at IS NULL），补偿走与回调完全相同的结算事务。
--   2. amount_cents 在 0010 里是 ADD COLUMN ... DEFAULT 0，历史 pending 单的 amount_cents
--      永远是 0，而回调金额比对用的就是它 —— 这些单永远无法结算。因此必须回填。
--      【约定】凡是新增参与校验的列，迁移必须自带回填语句，不能只靠 DEFAULT。
--   3. uk_order_paid_once (order_no, status) 与 uk_order_no 完全冗余（order_no 已唯一），
--      挡不住真正的风险：同一个平台交易号被复用到两个订单（一次付款发两份权益）。
--      换成 uk_trade_no(trade_no)；pending 单的 trade_no 为 NULL，唯一索引允许多个 NULL。
--
-- 不可逆风险：
--   - DROP uk_order_paid_once 与换成 uk_trade_no 都无法回退。
--   - 历史数据若存在重复 trade_no，ADD UNIQUE 会失败。重复本身就是资损线索，先核对：
--       SELECT trade_no, COUNT(*) c FROM `order` WHERE trade_no IS NOT NULL
--       GROUP BY trade_no HAVING c > 1;

ALTER TABLE `order`
  ADD COLUMN `granted_at` DATETIME(3) NULL DEFAULT NULL
    COMMENT '权益发放完成时间；NULL 表示钱到账但权益未发' AFTER `notified_at`;

-- 回填历史订单金额（分）。amount 是 DECIMAL(10,2)，四舍五入到分。
UPDATE `order` SET `amount_cents` = ROUND(`amount` * 100) WHERE `amount_cents` = 0;

-- 历史已支付单的权益在旧代码里已经发过（发完才轮到后续步骤），先整体标记为已发放，
-- 否则补偿任务会给所有历史订单再发一遍会员。
UPDATE `order` SET `granted_at` = COALESCE(`paid_at`, `created_at`)
 WHERE `status` = 'paid' AND `granted_at` IS NULL;

-- 再精确回退"确实没发出去"的那些：旧代码在发权益失败时写过 result='error:grant' 的
-- 审计，这些单是上面整体回填误伤的受害者。把它们的 granted_at 置回 NULL，
-- 交给上线后的补偿任务（status='paid' AND granted_at IS NULL）补发一次。
UPDATE `order` o
  JOIN `payment_log` l
    ON l.`out_trade_no` = o.`order_no` AND l.`result` = 'error:grant'
   SET o.`granted_at` = NULL
 WHERE o.`status` = 'paid';

ALTER TABLE `order` DROP INDEX `uk_order_paid_once`;

ALTER TABLE `order` ADD UNIQUE KEY `uk_trade_no` (`trade_no`);
