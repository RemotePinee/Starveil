SELECT bv.block_id,
       v.id, v.name, v.poster, v.backdrop, v.remarks, v.year, v.area,
       v.score, v.blurb, v.category_id,
       COALESCE(c.name, '') AS category_name,
       COALESCE(p.name, '') AS parent_name
FROM home_block_vod bv
JOIN home_block b ON b.id = bv.block_id
JOIN vod v ON v.id = bv.vod_id AND v.status = 'published' AND v.deleted_at IS NULL
LEFT JOIN category c ON c.id = v.category_id
LEFT JOIN category p ON p.id = c.parent_id
WHERE b.status = 'published'
  AND b.slot = ?
