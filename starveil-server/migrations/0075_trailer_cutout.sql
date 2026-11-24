-- 预告模块：抠图模式配置 + 每部片的透明主视觉。
--
-- 背景：Web 首页「新片预告」要复刻第三方站的观感——人物从暗背景里"浮"出来。
-- 那种效果的前提是**主体已从背景分离**（透明 PNG），CSS 只能做边缘羽化。
-- 所以这里存两样东西：
--   1) 模块级配置：是否走抠图、用哪家服务商、密钥（密钥由后台掩码回显）
--   2) 每部片的抠图产物 URL（人工抠图上传 / 以后接 API 自动生成都写这一列）
--
-- 为什么不加在 vod 表：抠图只服务预告板块，给全库 2000+ 片子加一列
-- 会把"预告专用字段"混进片库模型，也会让每个列表查询多扫一列宽表字段。

INSERT INTO `setting` (`key_name`, `value`) VALUES
  ('trailer_matting_mode', 'off'),
  ('trailer_matting_provider', ''),
  ('trailer_matting_access_key', ''),
  ('trailer_matting_secret', ''),
  ('trailer_matting_endpoint', '')
ON DUPLICATE KEY UPDATE `key_name` = `key_name`;

CREATE TABLE IF NOT EXISTS `trailer_cutout` (
  `vod_id`     INT UNSIGNED NOT NULL,
  `url`        VARCHAR(512) NOT NULL DEFAULT '',
  `source`     ENUM('manual','api') NOT NULL DEFAULT 'manual',
  `width`      INT UNSIGNED NOT NULL DEFAULT 0,
  `height`     INT UNSIGNED NOT NULL DEFAULT 0,
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`vod_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='预告用透明主视觉（抠图产物）';
