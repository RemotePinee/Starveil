-- 0004_home.sql
--
-- 首页配置与运营内容：站点配置 + 轮播 + 首页专区 + 快捷入口。
--
-- 命名对照（旧插件 / 旧 macCMS → 本库）：
--   cuican_setting(k,v)          → setting(key_name, value)
--   cuican_banner                → banner
--   cuican_block                 → home_block
--   cuican_block_vod             → home_block_vod
--   cuican_link                  → home_link
--
-- 约定：
-- - 状态位统一 `status ENUM('draft','published','offline')`，旧库用 tinyint 1/0；
--   枚举让"写错成 2"在插入时就报错，而不是静默按启用处理。
-- - 时间统一 DATETIME(3)，旧的 int 时间戳在导入时转换（见 tools/import）。
-- - 排序统一 `sort`（升序），与旧库 `sort` 语义一致，便于运营迁移。
-- - 不加外键：运营数据允许先建组后填片，引用完整性由 service 层保证。

CREATE TABLE IF NOT EXISTS `setting` (
  `key_name`   VARCHAR(64)  NOT NULL COMMENT '旧 cuican_setting.k；命名 <域>_<项>，如 ad_enabled',
  `value`      TEXT         NOT NULL COMMENT '旧 cuican_setting.v；JSON/数字/字符串统一按文本存',
  `updated_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`key_name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='站点与 UI 配置（128 个键，见 docs/settings.md）';

CREATE TABLE IF NOT EXISTS `banner` (
  `id`         INT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '旧 cuican_banner.id',
  `title`      VARCHAR(100) NOT NULL DEFAULT '',
  `subtitle`   VARCHAR(200) NOT NULL DEFAULT '',
  `pic`        VARCHAR(255) NOT NULL DEFAULT '',
  `vod_id`     INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '旧 cuican_banner.vod_id；0 表示纯链接',
  `url`        VARCHAR(255) NOT NULL DEFAULT '',
  `style`      VARCHAR(16)  NOT NULL DEFAULT '' COMMENT '旧 style；空=默认样式',
  `category_id` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '旧 type_id；按分类过滤用',
  `sort`       INT          NOT NULL DEFAULT 0,
  `status`     ENUM('draft','published','offline') NOT NULL DEFAULT 'published',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_status_sort` (`status`, `sort`),
  KEY `idx_category` (`category_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='首页轮播';

CREATE TABLE IF NOT EXISTS `home_block` (
  `id`         INT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '旧 cuican_block.id',
  `title`      VARCHAR(100) NOT NULL DEFAULT '',
  `subtitle`   VARCHAR(200) NOT NULL DEFAULT '',
  `layout`     VARCHAR(16)  NOT NULL DEFAULT 'row' COMMENT '旧 layout；row/grid 等',
  `slot`       ENUM('home','featured','hot','guess') NOT NULL DEFAULT 'home'
               COMMENT '旧 position；三张固定卡片位复用本表，与旧插件一致',
  `category_id` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '旧 type_id；0=不限分类',
  `sort`       INT          NOT NULL DEFAULT 0,
  `status`     ENUM('draft','published','offline') NOT NULL DEFAULT 'published',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_slot_status` (`slot`, `status`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='首页专区/卡片位';

CREATE TABLE IF NOT EXISTS `home_block_vod` (
  `id`       BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `block_id` INT UNSIGNED NOT NULL COMMENT '旧 cuican_block_vod.block_id',
  `vod_id`   INT UNSIGNED NOT NULL COMMENT '旧 cuican_block_vod.vod_id',
  `sort`     INT          NOT NULL DEFAULT 0,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_block_vod` (`block_id`, `vod_id`),
  KEY `idx_block_sort` (`block_id`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='专区内影片（有序）';

CREATE TABLE IF NOT EXISTS `home_link` (
  `id`          INT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '旧 cuican_link.id',
  `title`       VARCHAR(50)  NOT NULL DEFAULT '',
  `subtitle`    VARCHAR(50)  NOT NULL DEFAULT '',
  `bg`          VARCHAR(255) NOT NULL DEFAULT '' COMMENT '旧 bg；空则回退到目标影片封面',
  `icon`        VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '旧 icon；新客户端已改用背景图，保留兼容',
  `target_type` VARCHAR(16)  NOT NULL DEFAULT 'url' COMMENT 'url/vod/topic/live',
  `target_id`   INT UNSIGNED NOT NULL DEFAULT 0,
  `url`         VARCHAR(255) NOT NULL DEFAULT '',
  `sort`        INT          NOT NULL DEFAULT 0,
  `status`      ENUM('draft','published','offline') NOT NULL DEFAULT 'published',
  `created_at`  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at`  DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_status_sort` (`status`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='首页快捷入口';
