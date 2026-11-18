-- 0060_drop_vod_per_film_knobs.sql
--
-- 删除两个"只能改库"的影片级开关：
--   vod.try_see_seconds        0005 加入：按片配试看时长（秒）
--   vod.episode_price_points   0059 加入：按片配单集解锁积分价
--
-- 为什么删：后台唯一的影片写入口是 `POST /admin/api/vods/update`，它只改
-- category_id 与 status；这两列没有任何界面能写，也没有越界校验与审计记录——
-- 一个收费相关的旋钮只能手改数据库，等于没有阀门。
--
-- 删得起：上线以来两列都是 0 行使用（现场核对过），删掉对行为零变化——
-- 试看窗口回落到 setting.trysee_minutes，单集价回落到 setting.episode_points。
--
-- 以后真需要按片定价/按片试看：先做后台入口与校验，再加列。顺序反过来就会
-- 回到今天这个状态（列在、入口不在）。

ALTER TABLE `vod`
  DROP COLUMN `try_see_seconds`,
  DROP COLUMN `episode_price_points`;
