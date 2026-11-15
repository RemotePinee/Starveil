-- 0017_drop_dead_settings.sql
--
-- 下线一批"后台改了也没有任何效果"的设置键。
--
-- 依据（都核过代码，不是猜的）：
--   app_banner_style   客户端只解析成 bannerStyleCode，首页轮播固定 16:9，无人读取
--   banner_style       插件时代旧键，客户端连 DTO 都没有
--   banner_limit       客户端无对应字段，只随 startup 下发
--   app_ui_tab_fun     底部第二栏改由 bottom_tabs[].mode 决定（编排页），此键仅历史兼容
--   app_config_img     客户端无引用
--   app_config_url     客户端无引用
--   allowed_origins    服务端 CORS 未读取此键
--
-- 现在没有老客户端需要兼容（全新客户端 + 全新后端），所以直接从库里删掉，
-- 顺带从 startup 响应里移除，避免"设置里有、改了没用"的误导。
DELETE FROM `setting` WHERE `key_name` IN (
  'app_banner_style',
  'banner_style',
  'banner_limit',
  'app_ui_tab_fun',
  'app_config_img',
  'app_config_url',
  'allowed_origins'
);
