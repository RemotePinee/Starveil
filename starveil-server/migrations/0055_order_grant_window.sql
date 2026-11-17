-- 0055_order_grant_window.sql
--
-- 给订单补一对「本次发放区间」，退款按区间回退。
--
-- 现状（RevokeMembershipTx）：expires_at = GREATEST(expires_at - 本单天数, now)。
-- 只买过一单时它是对的；同一账号叠加买过多单就不对了：
--   两单各 30 天、已过了 55 天，退其中一单会把另一单剩下的 5 天一起清零。
-- 用户该丢的是「这一单买的那 30 天里还没用掉的部分」，
-- 而不是「两单之和减去已经过去的时间」——后者多扣的正是另一单的钱。
--
-- 修法：结算那一刻就算出这次发放的真实区间并落库（结算事务里已持有订单行锁，
-- 不会再被并发改）：
--   grant_from = 起算点，即用户当时的到期时间与 now 的较大者
--   grant_to   = 加上本单天数后的到期时间
-- 退款时把 expires_at 回退到 grant_from（不低于 now）即可，不用再猜「本单占哪一段」。
--
-- NULL 的语义：这张单是本次迁移之前结算的，没有区间可用，退款沿用旧口径（减天数）。
-- 不回填历史区间：grant_from 无法事后还原（当时的到期时间没记过），
-- 凭空按 granted_at 反推出来的区间会让退款算出更离谱的到期日。
ALTER TABLE `order`
  ADD COLUMN `grant_from` DATETIME(3) NULL DEFAULT NULL
    COMMENT '本次发放的起算点（结算时算出并落库）；NULL=迁移前结算的老单' AFTER `granted_at`,
  ADD COLUMN `grant_to` DATETIME(3) NULL DEFAULT NULL
    COMMENT '本次发放后的到期时间（结算时算出并落库）；NULL=迁移前结算的老单' AFTER `grant_from`;
