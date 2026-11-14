-- 0007_settings_seed.sql
--
-- 后台配置项种子 + 每日计数拆表。
--
-- 背景：旧插件把两类东西塞在同一张 cuican_setting 里：
--   1) 真正需要运营改的配置（约 100 个键）
--   2) 运行期计数，如 view_seconds_<user_id>_<yyyymmdd>、watch_claim_*
-- 第 2 类每天新增一批键，配置表会被撑成几千行，且无法按天聚合查询。
-- 这里把第 2 类拆成 view_seconds_daily 表，配置表只留配置。
--
-- 默认值策略：
--   - 开关类默认"安全值"（付费墙关、强制登录关、CDN 关）；
--   - 密钥类默认空串，绝不带线上真值；
--   - 数字类给能跑起来的默认（皮肤 3、首页 3 列、轮播 6 条）。
-- 全部 INSERT IGNORE：重复执行不覆盖运营已经改过的值。

CREATE TABLE IF NOT EXISTS `view_seconds_daily` (
  `account_id` BIGINT UNSIGNED NOT NULL,
  `day`        DATE            NOT NULL COMMENT '自然日，服务端按它做每日封顶',
  `seconds`    INT UNSIGNED    NOT NULL DEFAULT 0,
  `updated_at` DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`account_id`, `day`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='每日观看秒数（旧 cuican_setting 的 view_seconds_* 键）';

INSERT IGNORE INTO `setting` (`key_name`, `value`) VALUES
-- ===== 基础 =====
('shortplay_type_id', ''),
('shortplay_search_type_id', ''),
('shortplay_tab_type_ids', ''),
('app_theme_ui', '3'),
('ui_home_data', '3'),
('vip_group_id', '0'),
('app_force_login', '0'),
('app_detail_autoplay', '1'),
-- ===== 会员体系 =====
('member_enabled', '1'),
('vip_plans', '[]'),
('user_levels', '[]'),
-- ===== 付费墙与积分 =====
('paywall_enabled', '0'),
('shortplay_legacy_client_sign', '0'),
('shortplay_sign_secret', ''),
('episode_points', '0'),
('sign_points', '0'),
('watch_points', '0'),
('view_seconds_award_step', '0'),
('share_points', '0'),
('gold_per_yuan', '10'),
('withdraw_min_yuan', '1'),
-- ===== CDN 与试看 =====
('cdn_enabled', '0'),
('cdn_sign_type', 'tencent'),
('cdn_domain', ''),
('cdn_sign_key', ''),
('cdn_trysee_minutes', '0'),
('cdn_sign_rev', '0'),
('trysee_status', '0'),
('trysee_minutes', '0'),
('player_info', '{}'),
-- ===== 登录与注册 =====
('login_default', 'device'),
('login_modes', '["device","password"]'),
('register_modes', '["phone","account"]'),
('register_require_sms', '0'),
('device_recovery', '1'),
('device_recovery_salt', ''),
('sms_http_url', ''),
('sms_ttl_seconds', '300'),
('sms_daily_limit', '10'),
('session_secret', ''),
-- ===== 分享与支付引导 =====
('share_url', ''),
('pay_tip_msg', ''),
('pay_tip_url', ''),
('agreement_url', ''),
('privacy_url', ''),
-- ===== 详情页 =====
('detail_comment', '1'),
('detail_recommend', '1'),
('detail_score', '1'),
-- ===== 广告 =====
('ad_enabled', '1'),
('ad_platform', 'noop'),
('ad_consent_text', ''),
('ad_startup_html', ''),
('ad_ssv_secret', ''),
('ad_slot_splash', ''),
('ad_splash_image', ''),
('ad_splash_title', ''),
('ad_splash_url', ''),
('ad_splash_seconds', ''),
('ad_slot_feed', ''),
('ad_feed_image', ''),
('ad_feed_title', ''),
('ad_feed_subtitle', ''),
('ad_feed_url', ''),
('ad_feed_seconds', '5'),
('ad_feed_interval', '8'),
('ad_slot_pause', ''),
('ad_pause_image', ''),
('ad_pause_title', ''),
('ad_pause_url', ''),
('ad_pause_seconds', '5'),
('ad_slot_reward', ''),
('ad_reward_video', ''),
('ad_reward_video_upload', ''),
('ad_reward_image', ''),
('ad_reward_title', ''),
('ad_reward_url', ''),
('ad_reward_seconds', '5'),
('ad_slot_banner', ''),
('ad_banner_image', ''),
('ad_banner_title', ''),
('ad_banner_url', ''),
('ad_sdk_appid', ''),
-- ===== 广告平台（TradPlus） =====
('tradplus_app_id', ''),
('tradplus_splash', ''),
('tradplus_feed', ''),
('tradplus_pause', ''),
('tradplus_banner', ''),
('tradplus_reward', ''),
-- ===== 应用与首页 =====
('app_banner_style', '1'),
('app_ui_tab_fun', '0'),
('app_config_img', ''),
('app_config_url', ''),
('bottom_tab_icons', '1'),
('bottom_tabs', '[]'),
('banner_limit', '6'),
('banner_style', '1'),
('home_modules', '[]'),
('search_hot', ''),
('allowed_origins', '[]'),
-- ===== 系统 =====
('schema_version', '1'),
-- ===== 站点信息（原 macCMS 站点配置，独立后端自己持有）=====
('site_name', '星幕'),
('site_url', ''),
('site_logo', ''),
('site_icp', ''),
('site_keywords', ''),
('site_description', ''),
-- ===== 采集（原 macCMS 采集配置）=====
('collect_user_agent', ''),
('collect_timeout_seconds', '20'),
('collect_concurrency', '2'),
('collect_interval_minutes', '60'),
-- ===== 支付 =====
('pay_enabled', '0'),
('pay_notify_base', ''),
('pay_order_ttl_minutes', '30');
