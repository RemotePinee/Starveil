-- 0054_rename_unlock_table.sql
--
-- shortplay_unlock → episode_unlock。
--
-- 为什么改名：这张表存的是「账号 × 影片 × 集号」的解锁记录，正片付费墙、短剧、
-- 广告解锁三家共用同一张表、同一套唯一键。名字里的 shortplay_ 是短剧时代的遗留，
-- 会让后来的人以为它只服务短剧，于是给正片另建一张表——那时同一集在两条路径上
-- 各有一份状态，用户付了钱另一边仍显示未解锁，客服也说不清是哪张表漏写了。
--
-- 为什么用 RENAME 而不是建新表搬数据：
--   1. 数据量小，但这里真正的理由是 RENAME TABLE 是原子的：改名一次完成，
--      不存在「新表已建、老数据还在搬」的中间态，起服期间不会有请求读到半张表；
--   2. 索引与唯一键 uk_account_ep(account_id, vod_id, episode_no) 原样保留，
--      迁移里不需要重写表结构，也就没有搬数据时把唯一键建错、重复行插不进去的风险；
--   3. 建新表 + 双写 + 切读是给「要改结构」的场景准备的，这里只改名字。
--
-- 回滚：再写一个 0055 做反向 RENAME（episode_unlock → shortplay_unlock）并把表注释
-- 改回原样。迁移只前向：不要直接编辑本文件，改了校验和对不上，迁移器会拒绝启动。
--
-- 表注释也一起改：把「买一集全线路可看」写进 COMMENT，`SHOW CREATE TABLE` 就能看到，
-- 而不是只留在 internal/repo/mysql 的 Go 注释里，靠下一个人翻代码才发现。
--
-- 老数据：不需要任何处理。RENAME 保留全部行；account_id / vod_id / episode_no 的
-- 口径不变（vod_episode.episode_no 从 1 起，本表的 episode_no 同口径），
-- 用户已购的集在改名后照旧可播。解锁键里刻意不含线路 source_index，
-- 详见 internal/repo/mysql/client_extra.go 的表注释。

RENAME TABLE `shortplay_unlock` TO `episode_unlock`;

ALTER TABLE `episode_unlock`
  COMMENT='剧集解锁记录：正片付费墙 / 短剧 / 广告解锁共用，买一集全线路可看';
