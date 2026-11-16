-- 0040_member_group_default_guard.sql
--
-- 「注册后默认归入」的组必须全局唯一，且不能一个都没有。
--
-- 应用层（AdminSaveGroup）已经在事务里保证了这两点，但那只挡得住后台这条路：
-- 手工 SQL、数据导入、旧数据迁移都可能塞进第二个默认组。
-- 这里用生成列 + 唯一索引把「唯一」钉在数据库层。
--
-- 为什么不是直接 `UNIQUE (is_default)`：那张表里 is_default = 0 的行有很多，
-- 唯一索引会和它们全部冲突。生成列在「非默认」时取 NULL，MySQL 的唯一索引
-- 允许多个 NULL，于是「默认组只能有一个、非默认组不受限」正好被表达出来。
--
-- 「至少有一个」数据库层表达不了（那需要跨行的 CHECK，MySQL 不支持），
-- 所以这条仍然由 AdminSaveGroup 的校验负责。

-- 先把可能已经存在的多个默认组收敛成一个，否则加唯一索引会失败。
-- 保留 id 最小的那个——它是注册入口，换掉它等于改变已有用户的归属语义。
UPDATE `account_group` AS g
  JOIN (
    SELECT MIN(`id`) AS keep_id FROM `account_group` WHERE `is_default` = 1
  ) AS k
SET g.`is_default` = IF(g.`id` = k.`keep_id`, 1, 0)
WHERE k.keep_id IS NOT NULL;

ALTER TABLE `account_group`
  ADD COLUMN `default_flag` TINYINT
    GENERATED ALWAYS AS (IF(`is_default` = 1, 1, NULL)) STORED
    COMMENT '仅用于唯一索引：默认组取 1，其余取 NULL',
  ADD UNIQUE KEY `uk_group_default` (`default_flag`);
