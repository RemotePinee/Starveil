-- 0067_group_roles.sql
--
-- 账号组从「一个默认组」升级成「注册归入 + 设备/游客归入」两个固定角色，
-- 并在新部署时自带三个组：游客 / 普通用户 / VIP。
--
-- 约束：
--   - 两个角色各自全局唯一：生成列 + 唯一索引（与 0040 的 default_flag 同法）；
--   - 角色组不允许删除，只允许把角色转移到别的组；
--   - 游客组只决定"设备账号落在哪个组"，不参与会员定价；
--   - VIP 才是套餐的归属组：原默认组上的套餐迁到 VIP，买月卡不会进免费组。

ALTER TABLE `account_group`
  ADD COLUMN `guest_default` TINYINT(1) NOT NULL DEFAULT 0
    COMMENT '设备/游客登录后归入的组（全局唯一）' AFTER `is_default`,
  ADD COLUMN `guest_flag` TINYINT
    GENERATED ALWAYS AS (IF(`guest_default` = 1, 1, NULL)) STORED
    COMMENT '仅用于唯一索引：游客组取 1，其余取 NULL',
  ADD UNIQUE KEY `uk_group_guest` (`guest_flag`);

-- 1) 老库的占位默认组改名为「普通用户」（只改这个名字，不动 id/归属）
UPDATE `account_group` SET `name` = '普通用户'
WHERE `is_default` = 1 AND `name` = '默认会员';

-- 2) 没有注册默认组就建「普通用户」
INSERT INTO `account_group` (`name`, `status`, `is_default`, `guest_default`, `sort`)
SELECT '普通用户', 'published', 1, 0, 2
WHERE NOT EXISTS (SELECT 1 FROM `account_group` WHERE `is_default` = 1);

-- 3) 「游客」组：设备登录归入
INSERT INTO `account_group` (`name`, `status`, `is_default`, `guest_default`, `sort`)
SELECT '游客', 'published', 0, 1, 1
WHERE NOT EXISTS (SELECT 1 FROM `account_group` WHERE `guest_default` = 1);

-- 4) 「VIP」组：会员套餐的归属组
INSERT INTO `account_group` (`name`, `status`, `is_default`, `guest_default`, `sort`)
SELECT 'VIP', 'published', 0, 0, 3
WHERE NOT EXISTS (SELECT 1 FROM `account_group` WHERE `name` = 'VIP');

-- 5) 原默认组上的套餐改挂 VIP（它现在是免费组，买套餐不应还落在这里）
UPDATE `member_plan` AS p
  JOIN `account_group` AS vip ON vip.`name` = 'VIP'
  JOIN `account_group` AS def ON def.`is_default` = 1
SET p.`group_id` = vip.`id`
WHERE p.`group_id` = def.`id`;
