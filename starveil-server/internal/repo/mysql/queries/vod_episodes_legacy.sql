-- 回填完成前的兼容查询：vod_line 还没有行时按 vod_episode 反推线路。
--
-- 迁移先上、回填后跑，中间必然有一段"代码新、数据旧"的窗口。读取端若只认 vod_line，
-- 这段窗口里所有详情页都会变成空播放列表。sources() 只在 vod_line 查不到行时回落本查询，
-- 回填完成后这条路径自然失效，不需要开关。
SELECT source_index, source_name, episode_no, title, url
FROM vod_episode
WHERE vod_id = ? AND status <> 'broken'
ORDER BY source_index, episode_no
