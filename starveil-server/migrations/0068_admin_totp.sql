-- 0068_admin_totp.sql
--
-- 后台管理员 TOTP 两步验证。
-- 空串表示未启用；启用时存 Base32 secret（32 字符），登录时必须再验一次 6 位动态码。
-- 只增加列，不动历史数据；旧账号默认关闭，登录流程按空 secret 兼容。

ALTER TABLE `admin_user`
  ADD COLUMN `totp_secret` VARCHAR(64) NOT NULL DEFAULT '' AFTER `password_hash`;
