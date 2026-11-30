-- 0096_assistant_usage_audit.sql
--
-- 成本审计：补管理员、会话与请求 id，异常成本可定位到人和一次请求。
-- 只加列，不动已有行；历史行保持 NULL/空串。

ALTER TABLE `assistant_usage`
  ADD COLUMN `admin_id` BIGINT UNSIGNED NULL DEFAULT NULL COMMENT '后台管理员 id；c_end 为 NULL' AFTER `tier`,
  ADD COLUMN `session_id` CHAR(32) NULL DEFAULT NULL COMMENT 'C 端会话 cookie 的 sha256 前 32 hex（不存原文）' AFTER `admin_id`,
  ADD COLUMN `request_id` VARCHAR(64) NOT NULL DEFAULT '' COMMENT 'X-Request-Id，与访问日志对齐' AFTER `session_id`,
  ADD KEY `idx_admin_created` (`admin_id`, `created_at`);

-- 回滚：ALTER TABLE assistant_usage DROP KEY idx_admin_created, DROP COLUMN admin_id, DROP COLUMN session_id, DROP COLUMN request_id;
