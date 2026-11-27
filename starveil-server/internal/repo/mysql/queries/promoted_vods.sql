SELECT DISTINCT vod_id FROM banner WHERE status = 'published' AND vod_id > 0
UNION
SELECT DISTINCT bv.vod_id
FROM home_block_vod bv
JOIN home_block b ON b.id = bv.block_id
WHERE b.status = 'published' AND b.slot IN (%s)
