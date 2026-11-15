-- 0016_pay_channel_driver.sql
--
-- 支付通道补齐 driver：苹果CMS 的易支付插件把「驱动」当独立字段，
-- 与 provider（0009 留下的历史字段）并存，后台列表要能直接显示驱动名。
--
-- config 列 0009 已存在（JSON），这里不改结构，只约定内容为
-- {driver,url,pid,key,type}；后台读写时 key 只回掩码，保存时留空即沿用旧值。
--
-- 迁移只前向：已合并的 0009/0010 不再修改。

ALTER TABLE `pay_channel`
  ADD COLUMN `driver` VARCHAR(32) NOT NULL DEFAULT 'epay' COMMENT '支付驱动，当前仅支持 epay' AFTER `provider`;

-- 存量行统一标成 epay（0009 的 DEFAULT 已覆盖新行，这一句只兜住历史显式写入的空串）
UPDATE `pay_channel` SET `driver` = 'epay' WHERE `driver` = '';
