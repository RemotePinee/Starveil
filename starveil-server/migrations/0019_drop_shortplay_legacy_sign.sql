-- 0019_drop_shortplay_legacy_sign.sql
--
-- 下线短剧「客户端自签」两个键：shortplay_legacy_client_sign / shortplay_sign_secret。
--
-- 来源：苹果 CMS 插件 Controller\ShortPlayController.php 的历史兼容路径——
-- 老版 APK 把密钥编进包内、自己算签名解锁；插件注释自己写着风险：
-- 「反编译拿到密钥就能给任意 vod_id / episode_number 自签，完全不经过 Playback::trySee，
--   密钥一旦泄露等于整站没有付费墙」，并注明「现行客户端已不再自签」。
--
-- 核过本仓库：core/ 与 feature/ 里没有任何自签调用，新后端也未实现该路径，
-- 两个键在 Go 侧零引用。留着只会让人误以为可以开这条后门，直接删掉。
DELETE FROM `setting` WHERE `key_name` IN (
  'shortplay_legacy_client_sign',
  'shortplay_sign_secret'
);
