SELECT source_index, source_name, episode_no, title, url
FROM vod_episode
WHERE vod_id = ? AND status <> 'broken'
ORDER BY source_index, episode_no
