-- 0094_play_log_per_episode.sql
--
-- 断点续播按「集」独立：原来唯一键 (account_id, vod_id) 让每部片只有一条进度，
-- 切集就把上一集的断点覆盖。改成 (account_id, vod_id, episode_no)，
-- source_index 保留为「最近用哪条线路播的」，不参与唯一键（换线路不该丢进度）。
--
-- 存量数据天然满足新唯一键（旧键更严），直接换索引即可，不需要搬数据。
ALTER TABLE `play_log`
  DROP INDEX `uk_account_vod`,
  ADD UNIQUE KEY `uk_account_vod_ep` (`account_id`, `vod_id`, `episode_no`);

-- 回滚：ALTER TABLE play_log DROP INDEX uk_account_vod_ep,
--       ADD UNIQUE KEY uk_account_vod (account_id, vod_id);（回滚前需先清掉每部片多余集）
