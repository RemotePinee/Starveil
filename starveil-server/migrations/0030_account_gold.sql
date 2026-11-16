-- 0030_account_gold.sql
--
-- 为什么改：客户端 UserInfoDto 要 user_gold，而 account 表没有金币列，user_gold 只能恒 "0"。
--
-- 口径（先写清楚，免得后来的人看到 0 以为是 bug）：
--   这个库里没有金币业务——提现是把**积分**按 gold_per_yuan 换算成金额，从不写金币，
--   也没有任何发放/消费路径（account_ext 里也没有 gold 语义的键）。
--   所以 gold 当前恒 0 是预期值，加列只为让客户端 user_gold 将来不用改契约就能出真数。
--   真要做金币业务时必须同时建 gold_ledger（对账靠流水，余额只是缓存），
--   不要直接在这列上加减。
--
-- 不需要新列的部分：客户端要的 group_points_week / month / year 不必新建——
-- account_group 在 0011_schema_parity 里已经有 points_week / points_month / points_year，
-- 直接读那三列即可（后台 AdminSaveGroup 早就在写它们）。
--
-- 只前向。

ALTER TABLE `account`
  ADD COLUMN `gold` DECIMAL(14,2) NOT NULL DEFAULT 0 COMMENT '金币余额；当前无发放路径，恒 0 是预期（见 0030 文件头）' AFTER `points`;
