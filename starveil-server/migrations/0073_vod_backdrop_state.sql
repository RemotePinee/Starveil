-- 0073_vod_backdrop_state.sql
--
-- 横版海报补图状态。
--
-- backdrop 为空不等于"没补过"：采集站标准接口不下发横图（vod_pic_slide），
-- 补图 worker 必须能区分"还没试过"与"试过但没有匹配"，否则每一轮都会把
-- 同一批没有对应条目的片子重新查一遍 TMDB，配额全烧在重复请求上。
--
-- 状态语义：
--   0 待补   —— 队列本体，进程重启后仍是 0，天然断点续跑
--   1 已补   —— backdrop 已写入，不再参与筛选
--   2 无匹配 —— 查过了、确实没有；永久跳过，人工换图走后台编辑
--   3 失败   —— 连续 3 次请求失败才落到这里，避免一次网络抖动把片子排除
--
-- tries 统计的是**失败**次数：成功与无匹配都不再加，只有重试预算用它。
-- checked_at 只做排查用（"这条什么时候试过"），不参与筛选。

ALTER TABLE `vod`
  ADD COLUMN `backdrop_state` TINYINT NOT NULL DEFAULT 0
    COMMENT '横版海报补图状态：0待补 1已补 2无匹配 3失败' AFTER `backdrop`,
  ADD COLUMN `backdrop_tries` TINYINT NOT NULL DEFAULT 0
    COMMENT '横版海报补图失败次数，达到 3 次不再重试' AFTER `backdrop_state`,
  ADD COLUMN `backdrop_checked_at` DATETIME NULL DEFAULT NULL
    COMMENT '横版海报最后一次尝试时间' AFTER `backdrop_tries`,
  ADD INDEX `idx_vod_backdrop_state` (`backdrop_state`, `id`);

-- 四个配置键先落库：设置页只允许保存库里已存在的键（见 AdminHomeService.SaveSettings），
-- 不预置的话后台看不到这一组配置，而 backdrop_api_key 又必须能被自己的接口覆盖。
INSERT INTO `setting` (`key_name`, `value`) VALUES
  ('backdrop_api_key', ''),
  ('backdrop_categories', ''),
  ('backdrop_interval_ms', '1200'),
  ('backdrop_running', '0')
  ON DUPLICATE KEY UPDATE `key_name` = `key_name`;
