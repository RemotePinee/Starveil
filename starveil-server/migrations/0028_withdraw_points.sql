-- 0028_withdraw_points.sql
--
-- 为什么改：提现被拒时的退款是按"当前" gold_per_yuan 重算的（退款时现读 setting），
-- 用户申请后汇率一改就退错；而 withdraw 表也没记录申请时到底扣了多少积分，
-- 积分流水的 ref 还是空串，事后无法把这笔扣减和这张提现单对上。
--   1. 加 points 列记录申请时实际扣减的积分，退款按它退，与当前汇率无关；
--   2. 仓库代码改成先插 withdraw 拿到 id 再写流水，ref = withdraw.id，可按单对账。
--
-- 不可逆风险：历史行的 points 只能用"迁移执行时"的汇率回填，那个时间点的汇率已不可考。
-- 若该期间改过汇率，历史 pending 单的退款额只能是近似值，需要精确对账请人工核对：
--   SELECT id, amount, points, created_at FROM withdraw WHERE points = 0;

ALTER TABLE `withdraw`
  ADD COLUMN `points` DECIMAL(14,2) NOT NULL DEFAULT 0
    COMMENT '申请时实际扣减的积分，拒绝退款按此列退' AFTER `amount`;

UPDATE `withdraw` SET `points` = ROUND(`amount` * COALESCE(
  (SELECT CAST(`value` AS DECIMAL(10,2)) FROM `setting` WHERE `key_name` = 'gold_per_yuan' LIMIT 1), 10))
 WHERE `points` = 0;
