-- 专区影片（每个专区只回带前 N 部，由窗口函数在库里截断）。
--
-- 为什么要有这个文件：首页专区常见的配置是「10 个专区、每区几百部」，客户端却只渲染
-- 前几十部。原来的做法是全量取回再在内存里截断，网络与解码成本按倍数浪费。
-- 这里用 ROW_NUMBER() 分区编号，外层只留 rn <= ? —— 需要 MySQL 8.0。
--
-- `/*+filter*/` 是给可选分类条件留的位置（repo 会替换成空串或一段 AND 条件）：
-- 条件必须落在子查询内部，放在外层会先算完窗口再过滤，一行都省不掉。
SELECT block_id, id, name, poster, backdrop, remarks, year, area,
       score, blurb, category_id, category_name, parent_name
FROM (
  SELECT bv.block_id,
         v.id, v.name, v.poster, v.backdrop, v.remarks, v.year, v.area,
         v.score, v.blurb, v.category_id,
         COALESCE(c.name, '') AS category_name,
         COALESCE(p.name, '') AS parent_name,
         ROW_NUMBER() OVER (PARTITION BY bv.block_id ORDER BY bv.sort, bv.id) AS rn
  FROM home_block_vod bv
  JOIN home_block b ON b.id = bv.block_id
  JOIN vod v ON v.id = bv.vod_id AND v.status = 'published' AND v.deleted_at IS NULL
  LEFT JOIN category c ON c.id = v.category_id
  LEFT JOIN category p ON p.id = c.parent_id
  WHERE b.status = 'published'
    AND b.slot = ?/*+filter*/
) t
WHERE t.rn <= ?
ORDER BY t.block_id, t.rn
