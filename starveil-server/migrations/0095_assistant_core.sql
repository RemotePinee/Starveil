-- 0095_assistant_core.sql
--
-- AI 助手基础设施：埋点、成本计量、后台可配额度。
-- 只加表/加设置种子，不改已有结构。

CREATE TABLE IF NOT EXISTS `client_event` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `event`      VARCHAR(32)     NOT NULL COMMENT '白名单事件，如 vod_card_click',
  `vod_id`     INT UNSIGNED    NULL DEFAULT NULL,
  `target`     VARCHAR(16)     NOT NULL DEFAULT '' COMMENT 'detail | play',
  `position`   VARCHAR(32)     NOT NULL DEFAULT '' COMMENT 'assistant:<1-based index>',
  `platform`   VARCHAR(16)     NOT NULL DEFAULT '' COMMENT 'web | android',
  `created_at` DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_event_created` (`event`, `created_at`),
  KEY `idx_vod` (`vod_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='客户端埋点：白名单事件，不存 PII';

CREATE TABLE IF NOT EXISTS `assistant_usage` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `caller`        VARCHAR(16)     NOT NULL DEFAULT 'c_end' COMMENT 'c_end | admin',
  `call_type`     VARCHAR(24)     NOT NULL DEFAULT 'intent' COMMENT 'intent | rerank | admin_help',
  `tier`          VARCHAR(16)     NOT NULL DEFAULT '' COMMENT 'guest | user | member | admin',
  `provider`      VARCHAR(32)     NOT NULL DEFAULT '',
  `model`         VARCHAR(64)     NOT NULL DEFAULT '',
  `input_tokens`  INT UNSIGNED    NOT NULL DEFAULT 0,
  `output_tokens` INT UNSIGNED    NOT NULL DEFAULT 0,
  `latency_ms`    INT UNSIGNED    NOT NULL DEFAULT 0,
  `ttfb_ms`       INT UNSIGNED    NOT NULL DEFAULT 0,
  `finish_reason` VARCHAR(24)     NOT NULL DEFAULT '',
  `created_at`    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_caller_created` (`caller`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='模型调用成本：按 caller/call_type 汇总，不存 prompt';

INSERT INTO `setting` (`key_name`, `value`) VALUES
 ('assistant.quota.guest.ip_daily', '20'),
 ('assistant.quota.user.account_daily', '50'),
 ('assistant.quota.user.ip_daily', '200'),
 ('assistant.quota.member.account_daily', '50'),
 ('assistant.quota.member.ip_daily', '200'),
 ('assistant.quota.window_hours', '24'),
 ('assistant.session.turns', '20'),
 ('assistant.response_timeout_ms', '15000'),
 ('assistant.rerank.enabled', '0'),
 ('assistant.rerank.max_candidates', '8'),
 ('assistant.admin.model_enabled', '1')
ON DUPLICATE KEY UPDATE `key_name` = `key_name`;

-- 回滚：DROP TABLE client_event, assistant_usage; 删除对应 setting 行。
