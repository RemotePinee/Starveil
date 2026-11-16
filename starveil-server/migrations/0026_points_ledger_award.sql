-- 0026_points_ledger_award.sql
--
-- 为什么改：每日奖励（分享/观看）靠
--   SELECT COUNT(*) FROM points_ledger WHERE account_id=? AND reason=? AND ref=?
-- 判重，两个并发请求都读到 0 就会双倍发分（并发下 SELECT 读不到别的事务尚未提交的行）。
-- 把判重下沉成唯一键 uk_award(account_id, reason, ref)，由数据库保证"只有一个请求成功"，
-- 仓库代码改成靠 RowsAffected / 1062 冲突来判定，不再 SELECT COUNT。
--
-- ref 为什么要允许 NULL：普通流水（升级会员、解锁、签到）没有关联单号。
-- MySQL 唯一索引允许多个 NULL，却只允许一条空串 —— 空串会让第二笔普通流水直接写不进去。
-- 所以 ref 改为可空，空值统一写 NULL。
--
-- 不可逆风险：
--   1. 唯一键只能加一次，加完无法回退；
--   2. 下面第三条语句会把「重复行」的 ref 置 NULL 以便唯一键加得上 —— 这些行本身
--      不删除（余额与流水是审计依据），但会丢掉它们的关联号：
--        · 同一 (reason, ref) 的历史重复奖励，说明旧代码真的双发过（正是本缺陷），
--          对账要靠 id/created_at 人工核对；
--        · 任务奖励过去把 ref 写成日期，同一天领两个任务就会重复，任务归属以
--          task_log 为准（那里有 task_id）。
--      执行前先留档：
--        SELECT account_id, reason, ref, COUNT(*) c FROM points_ledger
--        GROUP BY account_id, reason, ref HAVING c > 1;
--   3. '' 改成 NULL 后，旧的 WHERE ref = '' 查不到这些行（仓库代码已同步改）。

ALTER TABLE `points_ledger`
  MODIFY COLUMN `ref` VARCHAR(64) NULL DEFAULT NULL
    COMMENT '关联单号/日期；无关联为 NULL（唯一键允许多个 NULL）';

UPDATE `points_ledger` SET `ref` = NULL WHERE `ref` = '';

-- 历史去重：每组只保留最早一行的 ref，其余置 NULL。派生表带 GROUP BY 会被物化，
-- 因此可以安全地一边读一边更新同一张表。
UPDATE `points_ledger` p
  JOIN (
    SELECT `account_id`, `reason`, `ref`, MIN(`id`) AS keep_id
      FROM `points_ledger`
     WHERE `ref` IS NOT NULL
     GROUP BY `account_id`, `reason`, `ref`
    HAVING COUNT(*) > 1
  ) d
    ON p.`account_id` = d.`account_id`
   AND p.`reason` = d.`reason`
   AND p.`ref` = d.`ref`
   AND p.`id` <> d.`keep_id`
   SET p.`ref` = NULL;

ALTER TABLE `points_ledger`
  ADD UNIQUE KEY `uk_award` (`account_id`, `reason`, `ref`);
