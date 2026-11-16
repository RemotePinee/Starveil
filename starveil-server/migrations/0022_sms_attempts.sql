-- 0022_sms_attempts.sql
--
-- 短信验证码防爆破。
--
-- 之前 VerifySmsCode 只比对哈希，失败不计数：6 位数字码在 5 分钟有效期内
-- 可以被反复穷举，一旦撞中一次 FindPass 就直接改掉别人的口令——拿到手机号的
-- 攻击者不需要接触手机就能接管账号。
--
-- 两道闸门：
--   1. sms_code.attempts：同一个码失败 5 次即作废（invalidated_at），
--      重置口令必须重新发码，攻击者的爆破预算被压回 5 次；
--   2. sms_block：被爆破的号码拉黑 15 分钟，堵住"作废→重发→再爆破"的循环
--      （重发本身还有日限额与 IP 限额，见 service 层）。
--
-- 计数落库而不是放内存：验证码本身就存在库里，进程重启后内存计数归零，
-- 攻击者等一次发布就能重新开始穷举。

ALTER TABLE `sms_code`
  ADD COLUMN `attempts` TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '已失败的校验次数',
  ADD COLUMN `invalidated_at` DATETIME(3) NULL DEFAULT NULL COMMENT '作废时间（失败超限）',
  ADD KEY `idx_phone_purpose_time` (`phone`, `purpose`, `created_at`);

CREATE TABLE IF NOT EXISTS `sms_block` (
  `phone`         VARCHAR(32) NOT NULL COMMENT 'E.164 之外的国内手机号，与 account.phone 同格式',
  `blocked_until` DATETIME(3) NOT NULL COMMENT '拉黑截止时间',
  `reason`        VARCHAR(64) NOT NULL DEFAULT '' COMMENT '拉黑原因，进日志用',
  `created_at`    DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`phone`),
  KEY `idx_blocked_until` (`blocked_until`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='短信验证码爆破拉黑名单';
