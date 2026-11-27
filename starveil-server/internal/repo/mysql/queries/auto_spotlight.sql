-- 自动切片候选：按一级分类取已上架影片，排除短剧/预告等运营不想上首页的分类。
-- 具体排序在 Go 侧按 mode 拼装（热度用 hits/score/updated_at，猜你喜欢用每日轮换种子），
-- 这样既能兼容 MySQL 5.7 不用窗口函数，也能一处改算法。
SELECT v.id, v.name, v.poster, v.backdrop, v.remarks, v.year, v.area,
       v.score, v.blurb, v.category_id,
       COALESCE(c.name, '') AS category_name,
       COALESCE(p.name, '') AS parent_name
FROM vod v
JOIN category c ON c.id = v.category_id
JOIN category p ON p.id = COALESCE(NULLIF(c.parent_id, 0), c.id)
WHERE v.status = 'published'
  AND v.deleted_at IS NULL
  AND v.poster <> ''
