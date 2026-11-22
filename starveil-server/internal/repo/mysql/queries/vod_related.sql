-- 同分类的相关推荐（排除自己），按热度取前 N 条。
SELECT v.id,
       v.name,
       v.poster,
       v.backdrop,
       v.remarks,
       v.year,
       v.area,
       v.score,
       v.blurb,
       v.category_id,
       COALESCE(c.name, '') AS category_name,
       COALESCE(p.name, '') AS parent_name
FROM vod v
LEFT JOIN category c ON c.id = v.category_id
LEFT JOIN category p ON p.id = c.parent_id
WHERE v.deleted_at IS NULL
  AND v.status = 'published'
  AND v.category_id = ?
  AND v.id <> ?
ORDER BY v.hits DESC, v.id DESC
LIMIT ?
