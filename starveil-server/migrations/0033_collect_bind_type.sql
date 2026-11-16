-- 0033_collect_bind_type.sql
--
-- 为什么改：0021:14 把 collect_bind.source_id 建成了 BIGINT UNSIGNED，而它引用的
-- collect_source.id 是 INT UNSIGNED（0012:9）。同名字段类型不一致会带来两个具体问题：
--   1) 按采集源 JOIN 或过滤时发生隐式类型转换，索引用不上（collect_bind 上现有的
--      uk_bind(source_id, source_type_id) 会在比较中被放弃），源一多就是全表扫；
--   2) 将来想补外键（collect_bind.source_id → collect_source.id）建不上，
--      MySQL 要求外键两端类型与符号完全一致。
-- 同时 local_type_id（本地分类 id）在 0021 里没有任何索引，但采集落库时正是按
-- "这个源的这个分类对应到哪个本地分类"反查绑定，缺索引只能全表扫。
--
-- 改成 INT UNSIGNED 之前要确认没有超界值：严格执行时 MODIFY 遇到超过 4294967295 的
-- 值会报 1264 而不是静默截断。采集源是后台手工配的，正常只有个位数到几十，
-- 核对语句（本迁移不执行它）：
--     SELECT MAX(source_id) AS max_source_id, COUNT(*) AS rows_total FROM collect_bind;
-- 结果若大于 4294967295，说明数据结构已经跑偏，需要人工处理而不是跑本迁移。
--
-- 不可逆风险：MODIFY 会重写 collect_bind 并重建 uk_bind（表很小，绑定是人工配置，
-- 量级在几十行）；改窄类型后，任何超过 INT UNSIGNED 的 source_id 都无法再写回去，
-- 但这类值本来就不该存在（collect_source.id 就是 INT UNSIGNED）。
-- 只前向。

ALTER TABLE `collect_bind`
  MODIFY COLUMN `source_id` INT UNSIGNED NOT NULL
    COMMENT '采集源 id（collect_source.id；类型必须与被引用列一致，见 0033 文件头）',
  ADD KEY `idx_local_type` (`local_type_id`);
