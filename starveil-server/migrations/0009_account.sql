-- 0009_account.sql
--
-- 账号与交易域：账号、会员组、收藏、播放记录、签到、短信、设备、订单、
-- 支付渠道、卡密、提现、积分流水。
--
-- 命名对照（旧 macCMS / 旧插件 → 本库）：
--   mac_user                 → account
--   mac_user.user_pwd        → account.password_hash
--   mac_user.user_random     → account.session_salt（cookie user_check 的盐）
--   mac_user.user_end_time   → account.expires_at
--   mac_user.user_points     → account.points
--   mac_group                → account_group
--   mac_ulog                 → favorite
--   mac_plog                 → play_log
--   cuican_sign              → sign_in
--   cuican_sms_code          → sms_code
--   cuican_user_ext          → account_ext
--   cuican_order             → `order`
--   cuican_pay_channel       → pay_channel
--   cuican_card / mac_card   → card
--   cuican_gold_withdraw     → withdraw
--   （新增）                  → points_ledger：积分变动必须可审计
--
-- 关键设计：
-- - 密码只存 bcrypt/argon2 哈希，算法前缀写在值里（$2a$ / $argon2id$）；
--   兼容旧 md5 的迁移在 service 层做一次升级，不在表上打补丁；
-- - 积分同时存"当前值"和"流水"，对账靠流水，余额只是缓存；
-- - 订单号唯一，支付回调靠 (order_no) 幂等。

CREATE TABLE IF NOT EXISTS `account_group` (
  `id`          INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `name`        VARCHAR(64)  NOT NULL DEFAULT '',
  `status`      ENUM('draft','published','offline') NOT NULL DEFAULT 'published',
  `popedom`     JSON         NULL COMMENT '权限位（旧 mac_group.group_popedom）',
  `points_daily` INT         NOT NULL DEFAULT 0 COMMENT '每日赠送积分',
  `sort`        INT          NOT NULL DEFAULT 0,
  `created_at`  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='会员组';

CREATE TABLE IF NOT EXISTS `account` (
  `id`             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '旧 mac_user.user_id',
  `group_id`       INT UNSIGNED NOT NULL DEFAULT 0,
  `username`       VARCHAR(64)  NOT NULL DEFAULT '',
  `password_hash`  VARCHAR(255) NOT NULL DEFAULT '' COMMENT '带算法前缀；空=仅设备登录',
  `session_salt`   CHAR(32)     NOT NULL DEFAULT '' COMMENT '旧 user_random；cookie user_check 用',
  `nickname`       VARCHAR(64)  NOT NULL DEFAULT '',
  `avatar`         VARCHAR(255) NOT NULL DEFAULT '',
  `email`          VARCHAR(128) NOT NULL DEFAULT '',
  `phone`          VARCHAR(32)  NOT NULL DEFAULT '',
  `status`         ENUM('active','banned','deleted') NOT NULL DEFAULT 'active',
  `points`         DECIMAL(14,2) NOT NULL DEFAULT 0 COMMENT '余额缓存，以 points_ledger 为准',
  `expires_at`     DATETIME(3)  NULL DEFAULT NULL COMMENT '旧 user_end_time',
  `invite_code`    VARCHAR(16)  NOT NULL DEFAULT '',
  `registered_at`  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `registered_ip`  VARCHAR(45)  NOT NULL DEFAULT '',
  `last_login_at`  DATETIME(3)  NULL DEFAULT NULL,
  `last_login_ip`  VARCHAR(45)  NOT NULL DEFAULT '',
  `login_count`    INT UNSIGNED NOT NULL DEFAULT 0,
  `created_at`     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at`     DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  `deleted_at`     DATETIME(3)  NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_username` (`username`),
  KEY `idx_phone` (`phone`),
  KEY `idx_group` (`group_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='账号';

CREATE TABLE IF NOT EXISTS `account_ext` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `k`          VARCHAR(64)  NOT NULL,
  `v`          TEXT         NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_account_key` (`account_id`, `k`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='账号扩展字段（旧 cuican_user_ext）';

CREATE TABLE IF NOT EXISTS `device` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id`   BIGINT UNSIGNED NOT NULL,
  `device_token` CHAR(64)     NOT NULL,
  `device_name`  VARCHAR(128) NOT NULL DEFAULT '',
  `created_at`   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `last_seen_at` DATETIME(3)  NULL DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_token` (`device_token`),
  KEY `idx_account` (`account_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='设备登录令牌';

CREATE TABLE IF NOT EXISTS `favorite` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `vod_id`     INT UNSIGNED NOT NULL,
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_account_vod` (`account_id`, `vod_id`),
  KEY `idx_account_time` (`account_id`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='收藏（旧 mac_ulog）';

CREATE TABLE IF NOT EXISTS `play_log` (
  `id`               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id`       BIGINT UNSIGNED NOT NULL,
  `vod_id`           INT UNSIGNED NOT NULL,
  `source_index`     INT UNSIGNED NOT NULL DEFAULT 0,
  `episode_no`       INT UNSIGNED NOT NULL DEFAULT 0,
  `position_seconds` INT UNSIGNED NOT NULL DEFAULT 0,
  `updated_at`       DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_account_vod` (`account_id`, `vod_id`),
  KEY `idx_account_updated` (`account_id`, `updated_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='播放记录（旧 mac_plog）';

CREATE TABLE IF NOT EXISTS `sign_in` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `day`        DATE         NOT NULL,
  `points`     DECIMAL(10,2) NOT NULL DEFAULT 0,
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_account_day` (`account_id`, `day`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='签到（旧 cuican_sign）';

CREATE TABLE IF NOT EXISTS `sms_code` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `phone`      VARCHAR(32)  NOT NULL,
  `code_hash`  CHAR(64)     NOT NULL,
  `purpose`    ENUM('register','findpass','login') NOT NULL DEFAULT 'register',
  `expires_at` DATETIME(3)  NOT NULL,
  `used_at`    DATETIME(3)  NULL DEFAULT NULL,
  `ip`         VARCHAR(45)  NOT NULL DEFAULT '',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_phone_time` (`phone`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='短信验证码（只存哈希）';

CREATE TABLE IF NOT EXISTS `points_ledger` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id` BIGINT UNSIGNED NOT NULL,
  `delta`      DECIMAL(14,2) NOT NULL,
  `reason`     VARCHAR(32)  NOT NULL COMMENT 'sign/watch/share/withdraw/order/card',
  `ref`        VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '关联单号/剧集',
  `balance`    DECIMAL(14,2) NOT NULL DEFAULT 0 COMMENT '变动后余额快照',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_account_time` (`account_id`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='积分流水（对账唯一依据）';

CREATE TABLE IF NOT EXISTS `order` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `order_no`    VARCHAR(32)  NOT NULL COMMENT '业务单号，支付回调幂等键',
  `account_id`  BIGINT UNSIGNED NOT NULL,
  `amount`      DECIMAL(10,2) NOT NULL,
  `payment`     VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '渠道标识',
  `status`      ENUM('pending','paid','failed','refunded','closed') NOT NULL DEFAULT 'pending',
  `plan`        VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '套餐标识（月/季/年）',
  `group_id`    INT UNSIGNED NOT NULL DEFAULT 0,
  `paid_at`     DATETIME(3)  NULL DEFAULT NULL,
  `created_at`  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at`  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_order_no` (`order_no`),
  KEY `idx_account_time` (`account_id`, `created_at`),
  KEY `idx_status_time` (`status`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='订单（旧 cuican_order）';

CREATE TABLE IF NOT EXISTS `pay_channel` (
  `id`         INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `code`       VARCHAR(32)  NOT NULL COMMENT '客户端传的 payment 值',
  `name`       VARCHAR(64)  NOT NULL DEFAULT '',
  `provider`   VARCHAR(32)  NOT NULL DEFAULT '' COMMENT 'epay/alipay/wxpay',
  `config`     JSON         NULL COMMENT '商户号/密钥等，读取时脱敏',
  `sort`       INT          NOT NULL DEFAULT 0,
  `status`     ENUM('draft','published','offline') NOT NULL DEFAULT 'published',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_code` (`code`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='支付渠道（旧 cuican_pay_channel）';

CREATE TABLE IF NOT EXISTS `card` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `card_no`    VARCHAR(64)  NOT NULL,
  `card_pwd`   VARCHAR(128) NOT NULL,
  `card_type`  VARCHAR(16)  NOT NULL DEFAULT 'vip',
  `card_value` INT          NOT NULL DEFAULT 0,
  `status`     ENUM('unused','used','disabled') NOT NULL DEFAULT 'unused',
  `used_by`    BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `used_at`    DATETIME(3)  NULL DEFAULT NULL,
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_card_no` (`card_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='卡密（旧 cuican_card / mac_card）';

CREATE TABLE IF NOT EXISTS `withdraw` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `account_id`   BIGINT UNSIGNED NOT NULL,
  `amount`       DECIMAL(10,2) NOT NULL,
  `method`       VARCHAR(16)  NOT NULL DEFAULT '' COMMENT 'alipay/wechat',
  `account_info` VARCHAR(128) NOT NULL DEFAULT '',
  `realname`     VARCHAR(32)  NOT NULL DEFAULT '',
  `qrcode`       VARCHAR(255) NOT NULL DEFAULT '',
  `status`       ENUM('pending','approved','rejected','paid') NOT NULL DEFAULT 'pending',
  `remark`       VARCHAR(255) NOT NULL DEFAULT '',
  `created_at`   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at`   DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_status_time` (`status`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='提现（旧 cuican_gold_withdraw）';
