-- 0029_indexes.sql
--
-- 为什么改：下面这些查询在数据量上来后会全表扫或走错索引。
--   - 提现列表：WHERE account_id ORDER BY id（缺 (account_id, id)）
--   - 分类榜 / 相关推荐：WHERE category_id + status + deleted_at ORDER BY hits
--   - 概览趋势：按 paid_at 统计（原 SQL 写的是 DATE(paid_at)=day，函数包住列索引直接失效，
--     仓库代码已同步改成半开区间 paid_at >= d.day AND paid_at < d.day + INTERVAL 1 DAY）
--   - 卡密：按状态翻页 (status, id)、按使用者查 used_by
--   - 评论审核队列：(status, id)
--   - 广告 SSV 幂等：payment_log(out_trade_no, result) 唯一键，让并发 SSV 回调只处理一次
--     （仓库改成 INSERT IGNORE + RowsAffected 判定，不再先 SELECT 再 INSERT）
--
-- 不可逆风险：payment_log 上很可能已经有同 (out_trade_no, result) 的重复审计行
-- （平台重试同一结论就会重复写），唯一键加不上，所以先把旧行删掉只留最新一条。
-- 这一步会丢掉被删掉的重复审计行，执行前请先备份：
--   SELECT out_trade_no, result, COUNT(*) c FROM payment_log GROUP BY out_trade_no, result HAVING c > 1;

DELETE p1 FROM `payment_log` p1
  JOIN `payment_log` p2
    ON p1.`out_trade_no` = p2.`out_trade_no`
   AND p1.`result` = p2.`result`
   AND p1.`id` < p2.`id`;

ALTER TABLE `payment_log` ADD UNIQUE KEY `uk_out_result` (`out_trade_no`, `result`);

ALTER TABLE `withdraw` ADD KEY `idx_account_id` (`account_id`, `id`);

ALTER TABLE `vod` ADD KEY `idx_category_rank` (`category_id`, `status`, `deleted_at`, `hits`);

ALTER TABLE `order` ADD KEY `idx_paid_at` (`paid_at`);

ALTER TABLE `card`
  ADD KEY `idx_status_id` (`status`, `id`),
  ADD KEY `idx_used_by` (`used_by`);

ALTER TABLE `comment` ADD KEY `idx_status_id` (`status`, `id`);
