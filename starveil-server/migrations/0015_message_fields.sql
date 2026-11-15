-- 0015_message_fields.sql
--
-- 消息推送与版本下发：字段集对齐苹果CMS插件（cuican_message / cuican_app_version）。
--
-- 消息从"标题 + 正文 + link_*"升级成可配置的弹窗卡片：
--   kind        ENUM('notice','push','system') → TINYINT，1 推送 / 2 公告
--   template    text / notice / update / card，决定客户端用哪套弹窗
--   cta/icon/badge/cover   卡片模板的按钮文案、图标、药丸、背景图
--   action_type/action_value  统一的跳转（none/vod/type/url），取代 link_*
--   forced/pinned           强制弹出、置顶
-- link_* 列保留不动：老客户端仍在读，也是这次回填 action_* 的来源。
--
-- 版本表复用既有列，不新开同义列：
--   version → name（版本名），build → code（版本号），只补 sha256。
--
-- 关于 IF NOT EXISTS：MySQL 8 的 ADD COLUMN 不支持这个修饰（那是 MariaDB 语法），
-- 迁移器按 schema_migrations 的版本 + 校验和只执行一次，故与 0011/0014 一样直接 ADD。

-- ---------- 消息：kind 收窄为整数 ----------
-- 分三步：先放宽成字符串保住旧值，再逐行映射，最后收窄成 TINYINT。
ALTER TABLE `message` MODIFY COLUMN `kind` VARCHAR(16) NOT NULL DEFAULT 'notice';

UPDATE `message` SET `kind` = IF(`kind` = 'push', '1', '2');

ALTER TABLE `message`
  MODIFY COLUMN `kind` TINYINT UNSIGNED NOT NULL DEFAULT 2 COMMENT '1 推送 / 2 公告';

-- ---------- 消息：补卡片字段 ----------
-- 新增列一律追加到表尾：单条 ALTER 里用 AFTER 指向同一条语句刚加的列，
-- 不同 MySQL 小版本上行为不一致，列顺序对命名查询没有影响，不冒这个险。
ALTER TABLE `message`
  ADD COLUMN `cta`          VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '主按钮文案，空=客户端按 kind 取默认值',
  ADD COLUMN `template`     VARCHAR(16)  NOT NULL DEFAULT 'text' COMMENT 'text/notice/update/card',
  ADD COLUMN `icon`         VARCHAR(16)  NOT NULL DEFAULT '' COMMENT 'fire/gift/crown/timer/tool/lantern/star/film/notice/gem',
  ADD COLUMN `badge`        VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '卡片左上角药丸文字',
  ADD COLUMN `cover`        VARCHAR(512) NOT NULL DEFAULT '' COMMENT '卡片模板背景图',
  ADD COLUMN `action_type`  VARCHAR(16)  NOT NULL DEFAULT 'none' COMMENT 'none/vod/type/url',
  ADD COLUMN `action_value` VARCHAR(512) NOT NULL DEFAULT '' COMMENT 'vod/type 是 id，url 是地址',
  ADD COLUMN `forced`       TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '强制弹出，关不掉',
  ADD COLUMN `pinned`       TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '置顶';

-- 旧数据回填：link_* → action_*
UPDATE `message` SET
  `action_type` = CASE
    WHEN `link_type` = 'url' OR `link_url` <> '' THEN 'url'
    WHEN `link_type` IN ('vod', 'type') AND `link_id` > 0 THEN `link_type`
    ELSE 'none'
  END,
  `action_value` = CASE
    WHEN `link_url` <> '' THEN `link_url`
    WHEN `link_type` IN ('vod', 'type') AND `link_id` > 0 THEN CAST(`link_id` AS CHAR)
    ELSE ''
  END
WHERE `link_type` <> '' OR `link_id` > 0 OR `link_url` <> '';

-- ---------- 版本：name/code 复用 version/build，只补 sha256 ----------
ALTER TABLE `app_version`
  MODIFY COLUMN `version` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '版本名（后台字段 name）',
  MODIFY COLUMN `build`   INT         NOT NULL DEFAULT 0  COMMENT '版本号（后台字段 code）',
  ADD COLUMN `sha256` CHAR(64) NOT NULL DEFAULT '' COMMENT 'APK 的 sha256（64 位小写 hex），安装前校验' AFTER `url`;
