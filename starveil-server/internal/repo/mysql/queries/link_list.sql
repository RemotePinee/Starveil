SELECT l.title, l.subtitle,
       COALESCE(NULLIF(l.bg, ''), CASE WHEN l.target_type = 'vod' THEN v.poster ELSE '' END) AS bg,
       l.target_type, l.target_id, l.url
FROM home_link l
LEFT JOIN vod v ON v.id = l.target_id AND l.target_type = 'vod'
WHERE l.status = 'published'
ORDER BY l.sort, l.id
