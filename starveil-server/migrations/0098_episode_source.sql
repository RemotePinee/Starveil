-- 0098_episode_source.sql
--
-- 给剧集加「由哪条采集绑定写入」的维度。
--
-- 为什么：之前删除陈旧剧集只按 (vod_id, source_index) 判定，而 source_index 是按
-- (作品, 采集站点, 线路名) 分配的，同源的两个绑定（别名被 promote 过）会共用同一个
-- source_index。按 sid 删差集会误删另一绑定回填的集，所以代码里加了 siblings>1 就
-- 不删差集的保守分支——代价是这类作品的集数只增不减，源站下架后后台数字不回落。
--
-- 加 source_vod_id 后，删除条件变成 (vod_id, source_vod_id, source_index,
-- episode_no)：两个绑定各自只删自己写过的行，共享 sid 也不再互相误伤。
--
-- 回填：历史行按主源 source_vod_id 打标；副源行会在下一次采集时被覆盖为该绑定的值，
-- 不影响可用性。源站 id 非数字时 CAST 得 0，与「未知绑定」同义。
--
-- 唯一键 uk_ep 保持不变：同一 (sid, 集号) 只有一行，共享 sid 时后采的绑定覆盖标记。

ALTER TABLE `vod_episode`
  ADD COLUMN `source_vod_id` BIGINT UNSIGNED NOT NULL DEFAULT 0 AFTER `source_index`,
  ADD KEY `idx_ep_source` (`vod_id`, `source_vod_id`);

UPDATE `vod_episode` e
  JOIN `vod` v ON v.id = e.vod_id
   SET e.source_vod_id = CAST(v.source_vod_id AS UNSIGNED);
