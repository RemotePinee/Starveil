-- 把历史观看记录折算成热度，并从此由观看记录维护 hits。
--
-- 背景：`vod.hits` 只在采集写入时带一次源站的值，客户端从头到尾没有上报过点击；
-- 榜单接口（vodPhbAll / vodphb）与列表的「按热度排序」却都读它，于是永远为空。
--
-- 口径：**一个账号看一部片 = 一次热度**。play_log 的唯一键是 (account_id, vod_id)，
-- 所以下面这条只累加"独立观看人数"，反复点同一部片不会刷榜。
-- 之后由 SaveProgress 在首次插入时 +1 继续维护（见 repo/mysql/account_activity.go）。
UPDATE vod v
JOIN (SELECT vod_id, COUNT(*) AS viewers FROM play_log GROUP BY vod_id) p ON p.vod_id = v.id
SET v.hits = v.hits + p.viewers;
