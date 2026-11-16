-- 0035_drop_dup_index.sql
--
-- 为什么改：0005:38-39 给 vod_episode 加的
--     idx_vod_source (vod_id, source_index, episode_no)
-- 与表上已有的约束完全重复：uk_ep 就是这三列的唯一索引（0001:64），
-- 而 idx_vod (vod_id, source_index)（0001:65）又是它的前缀。
-- 任何以 (vod_id)、(vod_id, source_index)、(vod_id, source_index, episode_no)
-- 为条件的查询都能走 uk_ep，这个索引对读没有任何增益，只让每次写入多维护一棵 B+ 树。
-- 采集一次要写几千集（ReplaceEpisodes），代价直接落在写路径上。
--
-- 不可逆风险：删索引本身可逆（按同样的列还能再加回来），执行时会短暂持有元数据锁；
-- 判断"不会有查询变慢"的依据是上面的前缀关系——(vod_id) 与 (vod_id, source_index)
-- 各自的可用索引都还在。若某个环境的 vod_episode 曾被人手工删掉 uk_ep/idx_vod，
-- 这条 ALTER 会连带留下一个真实的性能回退，执行前核对：
--     SHOW INDEX FROM vod_episode;
-- 本迁移假设 0001/0005 原样执行过（列与索引名未变）。
-- 只前向。

ALTER TABLE `vod_episode` DROP INDEX `idx_vod_source`;
