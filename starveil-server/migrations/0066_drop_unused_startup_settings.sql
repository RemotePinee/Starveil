-- 删除客户端已不再读取的六个启动字段。
--
-- 这些键来自旧 App 模板：新版客户端（以及 Web）都不消费，
-- 后台也没有对应输入框；留着只会让"配置项"和"实际生效"继续脱节。
-- 前向迁移：只删键，不改历史迁移的校验和。
DELETE FROM `setting`
 WHERE `key_name` IN (
   'app_cc_fd_jc',
   'app_home_ads',
   'vip_close_ad',
   'app_user_adurl',
   'vip_purchase',
   'online_recharge'
 );
