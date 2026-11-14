-- 0011_schema_parity.sql
--
-- 按线上 macCMS 实况修正表结构（2026-11-15 从生产库 schema 导出核对）。
--
-- 依据：
--   mac_danmaku  14 列  ← 弹幕（插件只做代理，数据在 macCMS）
--   mac_task     12 列  ← 任务定义
--   mac_task_log 10 列  ← 任务进度/领取（按天）
--   mac_group    22 列  ← 会员组（日/周/月/年赠送 + 活动积分与起止时间）
--   mac_card     10 列  ← 卡密（充值元 + 积分 + 销售状态）
--   mac_comment  14 列  ← 评论（点赞/点踩/举报/回复）
--
-- 之前 0008 建的 danmaku 只有 8 列，缺线路、类型、举报等，且时间用了整数；
-- 这里重建并对旧数据做无损搬迁。

-- ---------- 弹幕：重建为 mac_danmaku 结构 ----------
RENAME TABLE `danmaku` TO `danmaku_legacy`;

CREATE TABLE `danmaku` (
  `danmaku_id`       INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `vod_id`           INT UNSIGNED NOT NULL DEFAULT 0,
  `vod_sid`          TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '播放源线路，对应客户端 sid',
  `vod_nid`          SMALLINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '第几集',
  `user_id`          BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `user_name`        VARCHAR(30)  NOT NULL DEFAULT '' COMMENT '发送时的用户名快照',
  `danmaku_time`     FLOAT UNSIGNED NOT NULL DEFAULT 0 COMMENT '出现时间点（秒，可带小数）',
  `danmaku_type`     TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0 滚动 / 1 顶部 / 2 底部',
  `danmaku_color`    VARCHAR(10)  NOT NULL DEFAULT '#FFFFFF',
  `danmaku_text`     VARCHAR(200) NOT NULL DEFAULT '',
  `danmaku_ip`       INT UNSIGNED NOT NULL DEFAULT 0 COMMENT 'IPv4 转整数，与 macCMS 一致',
  `danmaku_send_time` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '发送时间戳',
  `danmaku_status`   TINYINT(1)   NOT NULL DEFAULT 1 COMMENT '1 正常 / 0 待审或屏蔽',
  `danmaku_report`   MEDIUMINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '被举报次数',
  PRIMARY KEY (`danmaku_id`),
  KEY `idx_vod_ep` (`vod_id`, `vod_sid`, `vod_nid`),
  KEY `idx_status_time` (`danmaku_status`, `danmaku_send_time`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='弹幕（对齐 mac_danmaku）';

INSERT INTO `danmaku` (vod_id, vod_nid, user_id, danmaku_time, danmaku_color, danmaku_text, danmaku_status)
SELECT vod_id, episode_no, account_id, at_second, COALESCE(NULLIF(color, ''), '#FFFFFF'), content,
       IF(status = 'published', 1, 0)
FROM `danmaku_legacy`;

DROP TABLE `danmaku_legacy`;

-- ---------- 任务：对齐 mac_task / mac_task_log ----------
CREATE TABLE IF NOT EXISTS `task` (
  `task_id`      INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `task_name`    VARCHAR(100) NOT NULL DEFAULT '',
  `task_type`    TINYINT(1)   NOT NULL DEFAULT 1 COMMENT '1 每日 / 2 一次性',
  `task_action`  VARCHAR(50)  NOT NULL DEFAULT '' COMMENT 'sign/watch/share/order/comment',
  `task_icon`    VARCHAR(255) NOT NULL DEFAULT '',
  `task_desc`    VARCHAR(255) NOT NULL DEFAULT '',
  `task_points`  INT UNSIGNED NOT NULL DEFAULT 0,
  `task_target`  INT UNSIGNED NOT NULL DEFAULT 1 COMMENT '完成所需次数/秒数',
  `task_sort`    INT          NOT NULL DEFAULT 0,
  `task_status`  TINYINT(1)   NOT NULL DEFAULT 1,
  `task_time_add` INT UNSIGNED NOT NULL DEFAULT 0,
  `task_time`    INT UNSIGNED NOT NULL DEFAULT 0,
  PRIMARY KEY (`task_id`),
  KEY `idx_status_sort` (`task_status`, `task_sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='任务定义（对齐 mac_task）';

CREATE TABLE IF NOT EXISTS `task_log` (
  `log_id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `user_id`        BIGINT UNSIGNED NOT NULL DEFAULT 0,
  `task_id`        INT UNSIGNED NOT NULL DEFAULT 0,
  `task_action`    VARCHAR(50)  NOT NULL DEFAULT '',
  `log_progress`   INT UNSIGNED NOT NULL DEFAULT 0,
  `log_status`     TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '0 进行中 / 1 已完成',
  `log_points`     INT UNSIGNED NOT NULL DEFAULT 0,
  `log_date`       DATE         NOT NULL,
  `log_time`       INT UNSIGNED NOT NULL DEFAULT 0,
  `log_claim_time` INT UNSIGNED NOT NULL DEFAULT 0,
  PRIMARY KEY (`log_id`),
  UNIQUE KEY `uk_user_task_date` (`user_id`, `task_id`, `log_date`),
  KEY `idx_user_date` (`user_id`, `log_date`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='任务进度（对齐 mac_task_log）';

INSERT IGNORE INTO `task` (task_name, task_type, task_action, task_desc, task_points, task_target, task_sort, task_status)
VALUES
  ('每日签到', 1, 'sign',  '每天签到领积分', 5, 1, 1, 1),
  ('观看时长', 1, 'watch', '看满指定时长领积分', 10, 1800, 2, 1),
  ('分享一次', 1, 'share', '每天首次分享领积分', 3, 1, 3, 1);

-- ---------- 会员组：补齐 mac_group 的 17 列 ----------
ALTER TABLE `account_group`
  ADD COLUMN `group_type` TEXT NULL COMMENT '组类型（mac_group.group_type）' AFTER `name`,
  ADD COLUMN `points_week`      INT NOT NULL DEFAULT 0 AFTER `points_daily`,
  ADD COLUMN `points_month`     INT NOT NULL DEFAULT 0 AFTER `points_week`,
  ADD COLUMN `points_year`      INT NOT NULL DEFAULT 0 AFTER `points_month`,
  ADD COLUMN `points_free`      TINYINT(1) NOT NULL DEFAULT 0 AFTER `points_year`,
  ADD COLUMN `act_points_day`   INT UNSIGNED NOT NULL DEFAULT 0 AFTER `points_free`,
  ADD COLUMN `act_points_week`  INT UNSIGNED NOT NULL DEFAULT 0 AFTER `act_points_day`,
  ADD COLUMN `act_points_month` INT UNSIGNED NOT NULL DEFAULT 0 AFTER `act_points_week`,
  ADD COLUMN `act_points_year`  INT UNSIGNED NOT NULL DEFAULT 0 AFTER `act_points_month`,
  ADD COLUMN `act_start_day`    INT UNSIGNED NOT NULL DEFAULT 0 AFTER `act_points_year`,
  ADD COLUMN `act_start_week`   INT UNSIGNED NOT NULL DEFAULT 0 AFTER `act_start_day`,
  ADD COLUMN `act_start_month`  INT UNSIGNED NOT NULL DEFAULT 0 AFTER `act_start_week`,
  ADD COLUMN `act_start_year`   INT UNSIGNED NOT NULL DEFAULT 0 AFTER `act_start_month`,
  ADD COLUMN `act_end_day`      INT UNSIGNED NOT NULL DEFAULT 0 AFTER `act_start_year`,
  ADD COLUMN `act_end_week`     INT UNSIGNED NOT NULL DEFAULT 0 AFTER `act_end_day`,
  ADD COLUMN `act_end_month`    INT UNSIGNED NOT NULL DEFAULT 0 AFTER `act_end_week`,
  ADD COLUMN `act_end_year`     INT UNSIGNED NOT NULL DEFAULT 0 AFTER `act_end_month`;

-- ---------- 卡密：补齐 mac_card 的金额/积分/销售状态 ----------
ALTER TABLE `card`
  ADD COLUMN `card_money`  DECIMAL(10,2) NOT NULL DEFAULT 0 COMMENT '充值金额（元）' AFTER `card_value`,
  ADD COLUMN `card_points` INT UNSIGNED NOT NULL DEFAULT 0 COMMENT '赠送积分' AFTER `card_money`,
  ADD COLUMN `sale_status` TINYINT(1) NOT NULL DEFAULT 1 COMMENT '1 可售 / 0 停售' AFTER `status`;

UPDATE `card` SET `card_points` = `card_value` WHERE `card_points` = 0;

-- ---------- 评论：补齐点赞/点踩/举报/回复 ----------
ALTER TABLE `comment`
  ADD COLUMN `user_name`   VARCHAR(30) NOT NULL DEFAULT '' COMMENT '发送时用户名快照' AFTER `account_id`,
  ADD COLUMN `reply_to`    BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '回复的评论 id' AFTER `content`,
  ADD COLUMN `comment_up`  INT UNSIGNED NOT NULL DEFAULT 0 AFTER `reply_to`,
  ADD COLUMN `comment_down` INT UNSIGNED NOT NULL DEFAULT 0 AFTER `comment_up`,
  ADD COLUMN `comment_report` INT UNSIGNED NOT NULL DEFAULT 0 AFTER `comment_down`;
