-- 列表用的列与固定条件。动态条件（分类/关键词/排序）由 repo 以白名单方式追加。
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
