-- 0034_collation.sql
--
-- 为什么改：0001-0033 里所有建表语句都只写了 `DEFAULT CHARSET=utf8mb4`，没写 COLLATE。
-- 没写 COLLATE 时每张表的排序规则取**服务器默认值**，于是同一个库在不同机器上行为不同：
--   MySQL 5.7 默认 utf8mb4_general_ci，MySQL 8.0 默认 utf8mb4_0900_ai_ci。
-- 这两个排序规则不是"差不多"：0900_ai_ci 基于 Unicode 9.0，重音与部分字符的等价类跟
-- general_ci 不一样（例如带变音符的字母、某些全角/特殊字母）。直接影响两处：
--   1) LIKE 与 = 的匹配结果——搜索「café」在两种规则下命中不同的行；
--   2) 唯一键的大小写/重音敏感性——uk_username、uk_card_no、uk_source、uk_bind 这些
--      唯一约束在不同机器上可能一张放行、一张报 1062。
-- 结果就是"开发环境能注册，线上报重复"。这里把所有业务表显式钉到同一个规则上。
-- （本仓库的部署目标是 MySQL 8.0+，见 docs/deploy.md；所以选 0900_ai_ci，与 8.0 默认一致，
--  唯一键的现有行为不变，只是从"看服务器心情"变成"写死在表上"。）
--
-- 只对 MySQL 8.0 有效：utf8mb4_0900_ai_ci 在 5.7 上不存在（ERROR 1273 Unknown collation）。
-- 如果确实要往 5.7 部署，必须在**首次应用本文件之前**把下面每一行的
-- utf8mb4_0900_ai_ci 换成 utf8mb4_unicode_ci；应用之后再改文件会命中迁移器的
-- 校验和比对（migrate.Apply 拒绝启动）。5.7 的 unicode_ci 与 0900_ai_ci 也不等价，
-- 换之前先确认线上唯一键没有依赖重音区分的值。
--
-- 表清单是逐个列出的，不用 information_schema 动态生成：动态 SQL 在迁移器里跑不通
-- （它按分号逐条 Exec，PREPARE/EXECUTE 不在同一个连接上），而且逐条列出来才能在
-- 出问题时一眼看出卡在哪张表。清单来自 0001-0033 的 CREATE TABLE，共 47 张业务表：
--   category, vod, vod_episode, setting, banner, home_block, home_block_vod, home_link,
--   admin_session, admin_login_attempt, admin_audit, view_seconds_daily, topic, topic_vod,
--   live_group, live, message, message_read, app_version, comment, gbook, danmaku,
--   ad_session, shortplay_unlock, account_group, account, account_ext, device, favorite,
--   play_log, sign_in, sms_code, points_ledger, order, pay_channel, card, withdraw,
--   payment_log, task, task_log, collect_source, collect_job, cron_task, admin_user,
--   collect_bind, sms_block, auth_attempt
-- 不含 schema_migrations：它由迁移器自己建（internal/platform/migrate），
-- 改它的排序规则不在业务表范围内，也会让迁移器的建表语句与库里的实际情况产生偏差。
--
-- 不可逆风险：
--   1) CONVERT TO 是整表重建（COPY 算法），执行期间每张表持有写锁，大表
--      （vod / play_log / points_ledger / admin_audit / payment_log）会明显阻塞写入，
--      请在停机窗口执行；重建后表空间会短暂膨胀（旧表空间释放）。
--   2) 排序规则变严/变松都可能让唯一键撞车：如果之前跑在 utf8mb4_bin 或
--      utf8mb4_general_ci 上，已有数据里可能存在 0900_ai_ci 认为相等的两行，
--      ALTER 会在重建时直接失败（1062 Duplicate entry）。执行前先核对：
--        SELECT username, COUNT(*) FROM account GROUP BY username COLLATE utf8mb4_0900_ai_ci HAVING COUNT(*) > 1;
--        SELECT card_no, COUNT(*) FROM card GROUP BY card_no COLLATE utf8mb4_0900_ai_ci HAVING COUNT(*) > 1;
--        SELECT source_type_id, COUNT(*) FROM category GROUP BY source_type_id COLLATE utf8mb4_0900_ai_ci HAVING COUNT(*) > 1;
--   3) 回退需要再写一个 CONVERT 回去的迁移（或 ALTER ... COLLATE），且无法恢复
--      原先"跟随服务器默认值"的状态——那本来就不是一个确定的状态。
-- 只前向。

ALTER TABLE `account` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `account_ext` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `account_group` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `ad_session` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `admin_audit` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `admin_login_attempt` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `admin_session` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `admin_user` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `app_version` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `auth_attempt` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `banner` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `card` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `category` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `collect_bind` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `collect_job` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `collect_source` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `comment` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `cron_task` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `danmaku` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `device` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `favorite` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `gbook` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `home_block` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `home_block_vod` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `home_link` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `live` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `live_group` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `message` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `message_read` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `order` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `pay_channel` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `payment_log` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `play_log` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `points_ledger` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `setting` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `shortplay_unlock` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `sign_in` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `sms_block` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `sms_code` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `task` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `task_log` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `topic` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `topic_vod` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `view_seconds_daily` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `vod` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `vod_episode` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
ALTER TABLE `withdraw` CONVERT TO CHARACTER SET utf8mb4 COLLATE utf8mb4_0900_ai_ci;
