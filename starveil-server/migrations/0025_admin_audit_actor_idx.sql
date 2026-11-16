-- 0025_admin_audit_actor_idx.sql
--
-- 审计按"人"检索。
--
-- 0014 已经给 admin_audit 加了 admin_id 列，但写入端一直没填（Audit 只传
-- 动作/目标/结果/IP/UA），查询端也没索引：既不知道是谁改的，也没法按人筛。
-- 这里补上 (admin_id, created_at) 索引，配合写入端填 id 使用。
--
-- 为什么不再加列：0014_admin_user.sql 已经 `ADD COLUMN admin_id`，
-- 重复加会让本迁移在已升级的库上直接失败（Duplicate column）。

ALTER TABLE `admin_audit`
  ADD KEY `idx_admin_time` (`admin_id`, `created_at`);
