-- 0061_pay_channel_icon.sql
--
-- 支付渠道图标。
--
-- 客户端会员页的支付方式原来只有「药丸 + 渠道名」，看起来像随手拼的：
-- 正规支付页每个渠道都带自己的品牌图标（支付宝蓝、微信绿…）。
--
-- 取值：图库/外链 URL（/uploads/... 或 https://...），空串表示没配，
-- 客户端退回内置的通用图标。存 URL 而不是把图片塞进表：图片走全局上传
-- （已有压缩与原图剥离 EXIF 的逻辑，见 handlers/admin_upload.go），
-- 这里只留指针，换图不必动结构。

ALTER TABLE `pay_channel`
  ADD COLUMN `icon` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '渠道图标 URL（/uploads/... 或 https://...），空=客户端用内置图标'
  AFTER `name`;
