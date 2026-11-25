-- 预告板块的「上首页清单」。
--
-- 分类里的片子是素材池（采集进来几十部），首页那一块只该展示运营挑过的几部，
-- 并且顺序由运营决定。之前直接把整个分类丢上去，等于把采集结果当成了编排结果。
--
-- 规则：
--   - 只有在这张表里的片才会出现在 v1.main/trailer 的 picks 里；
--   - sort 越小越靠前，同值时按 vod_id 升序（稳定排序，避免每次刷新顺序抖动）；
--   - 清单为空 → 首页整块不渲染（不回退到"全分类"，那样等于没配）。

CREATE TABLE IF NOT EXISTS `trailer_pick` (
  `vod_id`     INT UNSIGNED NOT NULL,
  `sort`       INT NOT NULL DEFAULT 0,
  `created_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`vod_id`),
  KEY `idx_sort` (`sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='预告板块上首页的片与顺序';
