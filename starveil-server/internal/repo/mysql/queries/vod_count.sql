-- 计数用。与 vod_list.sql 共享同一组过滤条件（由 repo 追加）。
SELECT COUNT(*) FROM vod v WHERE v.deleted_at IS NULL AND v.status = 'published'
