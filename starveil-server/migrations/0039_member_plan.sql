-- 0039_member_plan.sql
--
-- 会员套餐独立成表。
--
-- 旧模型（macCMS）：一个会员组 = 一个套餐，价格直接挂在 account_group 的
-- points_daily/week/month/year 四列上。问题有两个：
--   1. 语义混乱：这四个列一边表示「卖多少钱」，一边又和「赠送积分」混在同一张组表里；
--   2. 无法扩展：想加「季卡」「7 天体验卡」就得加列，想给同一个组配两档价格更做不到。
--
-- 新模型：组只描述「身份与权限」，套餐描述「卖什么、多少钱、买完进哪个组」。
--   account_group   身份 + 权限（popedom）
--   member_plan     套餐（period + price_cents + 目标 group_id）
--
-- 兼容：account_group 的四个 points_* 列保留不动。老客户端只认
-- group_points_*，服务端仍按「该组最便宜的一档」回填，保证老版本不断。
-- 新客户端读 member_plan 派生的 plans 数组。

CREATE TABLE IF NOT EXISTS `member_plan` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `group_id`    INT UNSIGNED NOT NULL DEFAULT 0
    COMMENT '购买后归入的会员组（account_group.id）',
  `title`       VARCHAR(64) NOT NULL DEFAULT ''
    COMMENT '套餐名，客户端展示用；留空则按 period 自动生成',
  `period`      ENUM('day','week','month','year') NOT NULL DEFAULT 'month'
    COMMENT '有效期单位',
  `days`        INT UNSIGNED NOT NULL DEFAULT 30
    COMMENT '有效天数（抵消 period 的默认值，支持「7 天体验卡」这类非标准时长）',
  `price_cents` INT UNSIGNED NOT NULL DEFAULT 0
    COMMENT '售价，单位「分」：3000 = 30.00 元',
  `status`      ENUM('draft','published','offline') NOT NULL DEFAULT 'published',
  `sort`        INT NOT NULL DEFAULT 0,
  `created_at`  DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  KEY `idx_group_status` (`group_id`, `status`),
  KEY `idx_status_sort` (`status`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='会员套餐';

-- 把现有组上的四档价格迁成套餐行。
-- 价格单位从「角」（旧 points_* 是 ×0.1 元）换成「分」（×0.01 元），所以要 /10 *100 = *10。
-- 只迁 > 0 的档位：0 在老模型里的含义是「不卖这一档」。
INSERT INTO `member_plan` (`group_id`, `title`, `period`, `days`, `price_cents`, `status`, `sort`)
SELECT `id`, CONCAT(`name`, '·日卡'), 'day', 1, `points_daily` * 10, 'published', 10
  FROM `account_group` WHERE `points_daily` > 0;

INSERT INTO `member_plan` (`group_id`, `title`, `period`, `days`, `price_cents`, `status`, `sort`)
SELECT `id`, CONCAT(`name`, '·周卡'), 'week', 7, `points_week` * 10, 'published', 20
  FROM `account_group` WHERE `points_week` > 0;

INSERT INTO `member_plan` (`group_id`, `title`, `period`, `days`, `price_cents`, `status`, `sort`)
SELECT `id`, CONCAT(`name`, '·月卡'), 'month', 30, `points_month` * 10, 'published', 30
  FROM `account_group` WHERE `points_month` > 0;

INSERT INTO `member_plan` (`group_id`, `title`, `period`, `days`, `price_cents`, `status`, `sort`)
SELECT `id`, CONCAT(`name`, '·年卡'), 'year', 365, `points_year` * 10, 'published', 40
  FROM `account_group` WHERE `points_year` > 0;

-- 组表上补两列语义：
--   is_default  注册后默认归入哪个组（0 = 不归组，仍是普通用户）
--   popedom_note 权限的给人看的说明（popedom 本身是 JSON，后台不好直接编辑）
ALTER TABLE `account_group`
  ADD COLUMN `is_default` TINYINT(1) NOT NULL DEFAULT 0
    COMMENT '1 = 注册后自动归入此组（全局只能有一个）',
  ADD COLUMN `popedom_note` VARCHAR(255) NOT NULL DEFAULT ''
    COMMENT '权限说明，仅供后台展示；真正生效的是 popedom 列';
