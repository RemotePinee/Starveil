-- 0023_auth_attempt.sql
--
-- 客户端侧频控计数（登录 / 注册 / 找回密码 / 发短信 / 弹幕）。
--
-- 为什么不用进程内的令牌桶：单实例重启后计数清零，等于每次发布送攻击者
-- 一轮新的爆破额度；PBKDF2 10 万次迭代让登录接口每次尝试都要烧几十毫秒 CPU，
-- 内存计数被重置就是一条现成的 CPU DoS 通道。计数落库，重启不丢。
--
-- 表是"追加 + 滑动窗口查询"，不是"计数行 + 定时清零"：
-- 追加写入没有读改写竞争，多个进程并存也不会互相盖掉；窗口边界天然滑动。
-- 代价是行数增长，由定时任务按天清理（AdminAuthStore.CleanupExpired）。
--
-- subject 是"维度键"，形如 ip:1.2.3.4 / user:alice / phone:138... / all；
-- scope 先分组再按 subject 计数，登录失败不会吃掉发短信的额度。

CREATE TABLE IF NOT EXISTS `auth_attempt` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `scope`      VARCHAR(32)  NOT NULL COMMENT 'login/register/findpass/sms_send/danmaku',
  `subject`    VARCHAR(120) NOT NULL COMMENT '维度键：ip:1.2.3.4 / user:alice / all',
  `succeeded`  TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '0 失败（参与退避）/ 1 成功（仅配额计数）',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_scope_subject_time` (`scope`, `subject`, `created_at`),
  KEY `idx_time` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='客户端频控计数（滑动窗口）';
