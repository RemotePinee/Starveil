-- 线路在前、剧集在后：退役线与空线也必须出现在 vod_play_list 里。
--
-- 过渡期契约：vod_play_list 包含该作品的全部 vod_line、按 sid 升序、sid 在 vod 内稠密。
-- 所以不能从 vod_episode 反推线路——某条线 0 集（退役/拆回中）时会整条消失，
-- 老客户端按"数组下标"、新客户端按 sid 对号，缺一条就会串线。
-- l.status='ready' 必须写在 ON 里：写到 WHERE 会把整条退役线过滤掉。
SELECT l.sid, l.from_code, e.episode_no, e.title, e.url
FROM vod_line l
LEFT JOIN vod_episode e
       ON e.vod_id = l.vod_id
      AND e.source_index = l.sid
      AND l.status = 'ready'
      AND e.status <> 'broken'
WHERE l.vod_id = ?
ORDER BY l.sid, e.episode_no
