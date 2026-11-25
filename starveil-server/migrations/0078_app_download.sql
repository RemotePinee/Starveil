-- Web 顶栏「手机图标悬浮展示 App 下载二维码」的后台可配置链接。
--
-- 仅维护 Android 下载地址（http(s)://...）；iOS 端在 Web 侧固定展示「计划中」，
-- 暂不暴露未接线的空输入框，避免运营误以为填了就会上线。
INSERT INTO `setting` (`key_name`, `value`) VALUES
  ('app_download_android_url', '')
ON DUPLICATE KEY UPDATE `key_name` = `key_name`;
