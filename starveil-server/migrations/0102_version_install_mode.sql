-- iOS 版本分发模式（Android 固定为空）：
--   ipa_source : 未签名 IPA 直链（开源 0 成本：自动同步软件源 JSON，支持 SideStore / AltStore / 轻松签 / 巨魔 / 浏览器下载）
--   cert_site  : 证书站分发页（逸雨签等 UDID 证书站应用管理页 / 自定义下载页，点击跳 Safari 在线重签安装）
--   ota        : 正规企业签 / 超级签 / Ad-Hoc OTA 一键直装（填已签名 IPA 自动生成 manifest.plist，或直接填 itms-services://）
ALTER TABLE `app_version`
  ADD COLUMN `install_mode` VARCHAR(24) NOT NULL DEFAULT '' COMMENT 'iOS 分发模式：ipa_source / cert_site / ota' AFTER `platform`;
