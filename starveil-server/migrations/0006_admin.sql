-- 0006_admin.sql
--
-- 后台鉴权与审计。三张表解决三件事：
--   admin_session        令牌可吊销（改密码、登出、发现异常时立即失效）
--   admin_login_attempt  登录频控落库（进程重启不丢，也便于事后取证）
--   admin_audit          写操作审计（谁、从哪、改了什么、何时）
--
-- 设计要点：
-- - 只存令牌的 SHA-256，不存原文：库被拖走也无法直接登录；
-- - IP 用 VARBINARY(16) 存 inet6_aton 结果，兼容 IPv6 且省空间；
-- - 审计只记"动作 + 目标 + 结果摘要"，不记字段值与密码。

CREATE TABLE IF NOT EXISTS `admin_session` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `token_hash`   CHAR(64)     NOT NULL COMMENT 'sha256(令牌原文)，不存原文',
  `ip`           VARBINARY(16) NOT NULL DEFAULT '' COMMENT 'inet6_aton(客户端 IP)',
  `user_agent`   VARCHAR(255) NOT NULL DEFAULT '',
  `created_at`   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `last_seen_at` DATETIME(3)  NULL DEFAULT NULL,
  `expires_at`   DATETIME(3)  NOT NULL,
  `revoked_at`   DATETIME(3)  NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_token_hash` (`token_hash`),
  KEY `idx_expires` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='后台会话（可吊销）';

CREATE TABLE IF NOT EXISTS `admin_login_attempt` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `ip`         VARBINARY(16) NOT NULL DEFAULT '',
  `succeeded`  TINYINT(1)    NOT NULL DEFAULT 0,
  `created_at` DATETIME(3)   NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_ip_time` (`ip`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='登录尝试（频控与取证）';

CREATE TABLE IF NOT EXISTS `admin_audit` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `action`     VARCHAR(64)  NOT NULL COMMENT '如 home.banner.save',
  `target`     VARCHAR(128) NOT NULL DEFAULT '' COMMENT '目标标识，如 banner:12',
  `result`     ENUM('ok','rejected','failed') NOT NULL DEFAULT 'ok',
  `ip`         VARBINARY(16) NOT NULL DEFAULT '',
  `user_agent` VARCHAR(255) NOT NULL DEFAULT '',
  `detail`     JSON NULL COMMENT '附加信息（不含密码/令牌）',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_action_time` (`action`, `created_at`),
  KEY `idx_time` (`created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='后台操作审计';
