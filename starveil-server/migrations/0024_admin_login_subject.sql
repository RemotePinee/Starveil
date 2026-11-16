-- 0024_admin_login_subject.sql
--
-- 后台登录频控补"用户名"维度。
--
-- 原先只有 IP 维度（admin_login_attempt.ip）。部署在反向代理后，公网 IP 指的是
-- 反代，所有管理员共用同一个键：一个脚本试错 5 次，`CountFailures` 就把
-- 整个后台的登录锁 15 分钟——锁的是运营，不是攻击者。反过来，只按 IP 计数
-- 也拦不住"换 IP 撞同一个账号"的定向爆破。
--
-- 所以两个维度都要：subject 记 `ip:<地址>` 或 `user:<用户名>`，互不影响。
-- ip 列保留（取证要原始地址，subject 只是计数键）。

ALTER TABLE `admin_login_attempt`
  ADD COLUMN `subject` VARCHAR(120) NOT NULL DEFAULT '' COMMENT '计数维度键：ip:x / user:y' AFTER `id`,
  ADD KEY `idx_subject_time` (`subject`, `created_at`);

-- 历史行按 IP 回填，避免升级后 IP 维度的窗口凭空恢复。
UPDATE `admin_login_attempt`
   SET `subject` = CONCAT('ip:', COALESCE(INET6_NTOA(`ip`), ''))
 WHERE `subject` = '';
