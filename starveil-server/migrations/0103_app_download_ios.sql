-- iOS 下载链接：Web 顶栏二维码在 iOS 侧使用；留空时回落到「系统 → 版本下发」最新已发布 iOS 地址。
--
-- 0078 只插了 Android 键（当时 iOS 还是「计划中」），后来后台加了 iOS 输入框与
-- `app_download_ios_url` 字段，但漏了这条种子数据；AdminHomeService.SaveSettings
-- 只接受库里已存在的键，于是保存会报「未知配置项 app_download_ios_url」。
INSERT INTO `setting` (`key_name`, `value`) VALUES
  ('app_download_ios_url', '')
ON DUPLICATE KEY UPDATE `key_name` = `key_name`;
