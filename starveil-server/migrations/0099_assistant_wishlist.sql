-- 0099_assistant_wishlist.sql
--
-- AI 助手求片清单与商业化策略设置：
--   - assistant_wishlist：记录大模型推荐但片库暂未收录的片名与用户求片次数；
--   - 新增 assistant.allow_unlisted / assistant.web_shortplay_filter / assistant.max_cards 设置项。

CREATE TABLE IF NOT EXISTS `assistant_wishlist` (
  `id`                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `vod_name`          VARCHAR(120)    NOT NULL,
  `norm_name`         VARCHAR(120)    NOT NULL,
  `vod_year`          VARCHAR(16)     NOT NULL DEFAULT '',
  `type_name`         VARCHAR(32)     NOT NULL DEFAULT '',
  `hits`              INT UNSIGNED    NOT NULL DEFAULT 1,
  `status`            VARCHAR(16)     NOT NULL DEFAULT 'pending' COMMENT 'pending | fulfilled | ignored',
  `last_requested_at` DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `created_at`        DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_norm_name` (`norm_name`),
  KEY `idx_status_hits` (`status`, `hits`, `last_requested_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='AI 助手未收录影片求片榜单';

INSERT INTO `setting` (`key_name`, `value`) VALUES
 ('assistant.allow_unlisted', '1'),
 ('assistant.web_shortplay_filter', '0'),
 ('assistant.max_cards', '6')
ON DUPLICATE KEY UPDATE `key_name` = `key_name`;

-- 回滚：DROP TABLE IF EXISTS assistant_wishlist; DELETE FROM setting WHERE key_name IN
--   ('assistant.allow_unlisted','assistant.web_shortplay_filter','assistant.max_cards');
