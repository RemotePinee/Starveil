-- 0014_admin_user.sql
--
-- 后台账号体系：从"单一环境变量口令"升级为"账号 + 口令"。
--
-- 背景：生产后台需要区分操作人（审计要记是谁改的），单口令做不到。
-- 口令用 PBKDF2 存哈希（与客户端账号同一套实现，见 domain/account/password.go）。
-- 旧的 ADMIN_PASSWORD 环境变量保留为**引导用**：启动时若表里没有账号，
-- 用它创建第一个管理员，之后就以库里的账号为准。

CREATE TABLE IF NOT EXISTS `admin_user` (
  `id`            INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `username`      VARCHAR(32)  NOT NULL,
  `password_hash` VARCHAR(255) NOT NULL,
  `status`        ENUM('active','disabled') NOT NULL DEFAULT 'active',
  `last_login_at` DATETIME(3)  NULL DEFAULT NULL,
  `last_login_ip` VARCHAR(45)  NOT NULL DEFAULT '',
  `created_at`    DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_username` (`username`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='后台管理员';

-- 会话绑定到具体管理员，审计才能落到人
ALTER TABLE `admin_session`
  ADD COLUMN `admin_id` INT UNSIGNED NOT NULL DEFAULT 0 AFTER `token_hash`,
  ADD KEY `idx_admin` (`admin_id`);

-- 审计表补操作人
ALTER TABLE `admin_audit`
  ADD COLUMN `admin_id` INT UNSIGNED NOT NULL DEFAULT 0 AFTER `id`;
