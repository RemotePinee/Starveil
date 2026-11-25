-- 按 vod_id 取启用中的幻灯片图（首页全局轮播优先于分类轮播，再按后台 sort/id 升序）。
SELECT pic
FROM banner
WHERE status = 'published'
  AND vod_id = ?
  AND pic <> ''
ORDER BY CASE WHEN category_id = 0 THEN 0 ELSE 1 END, sort, id
LIMIT 1
