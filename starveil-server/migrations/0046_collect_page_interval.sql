-- 0046_collect_page_interval.sql
--
-- 采集翻页的间隔（毫秒）。
--
-- 之前连续翻页是零间隔：采 1000 页就是连着打 1000 个请求，
-- 中间不停。源站限流时会被直接 429/403，而运营看不出是"自己打太快"。
--
-- 默认 0 保持现有行为（本地/自建源站不需要节流），
-- 对外部源站建议填 200-500。
INSERT INTO `setting` (`key_name`, `value`) VALUES ('collect_page_interval_ms', '0')
  ON DUPLICATE KEY UPDATE `key_name` = `key_name`;
