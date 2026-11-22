-- 自投激励视频的服务端观看校验。
--
-- 仅靠客户端倒计时无法阻止直接调 complete；服务端至少要求：
-- 会话开始后有过 progress 心跳、进度达到 required_sec、且真实经过时间达到门槛。
-- 这不是第三方 SSV（自投素材没有广告平台回调），但能挡住“点一下直接解锁”。
ALTER TABLE `ad_session`
  ADD COLUMN `required_sec` INT UNSIGNED NOT NULL DEFAULT 0 AFTER `slot`,
  ADD COLUMN `started_at` DATETIME(3) NULL AFTER `required_sec`,
  ADD COLUMN `progress_sec` INT UNSIGNED NOT NULL DEFAULT 0 AFTER `started_at`,
  ADD COLUMN `progress_at` DATETIME(3) NULL AFTER `progress_sec`;
