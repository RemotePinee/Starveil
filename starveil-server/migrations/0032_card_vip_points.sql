-- 0032_card_vip_points.sql
--
-- 为什么改：0011:112 写的是
--     UPDATE card SET card_points = card_value WHERE card_points = 0
-- 它把**所有**卡片的 card_value 复制进 card_points。对 points 卡没错（面值就是积分），
-- 对 vip 卡是语义错误：vip 卡的 card_value 是**天数**，于是「30 天会员卡」在后台被记成
-- 「赠送 30 积分」。数据与行为还对不上：核销时 lockCard 只在 card_money>0 时折算积分，
-- vip 卡走 extendAccount 只加到期时间，card_points 根本不会发出去
-- （commerce.go:171-176 / 179-195）。结果是后台报表多算积分、运营按卡片列表
-- 也判断不出哪张卡真的送积分。
--
-- 影响范围（本次没有连库，判断依据写在下面，而不是先 SELECT 再拍脑袋）：
--   - card_points 这一列是 0011 才加的，加入时的唯一写入者就是 0011:112 那条批量 UPDATE；
--     所以在 0011 之后、运营手工改过之前，card_type='vip' 的行必然满足
--     card_points = card_value（都是天数）。
--   - 本次按用户可见语义取更严格的口径：**所有** card_type='vip' 且 card_points>0 的行归零，
--     因为这一列对 vip 卡从来没有过可信的独立配置：任何非零值都可能来自那次复制。
--   - card_type 为 points 或其它值的行不动（它们的 card_value 确实是积分面值）。
--   执行前想先看清范围（本迁移没有执行它，只作为核对用，行数以此为准）：
--     SELECT card_type, COUNT(*) AS rows_hit, SUM(card_points) AS points_total
--       FROM card WHERE card_type = 'vip' AND card_points > 0 GROUP BY card_type;
--   以及反查"疑似 0011 复制出来的行"（card_points 与 card_value 完全相同）：
--     SELECT COUNT(*) FROM card WHERE card_type = 'vip' AND card_points > 0 AND card_points = card_value;
--
-- 修法：vip 卡的 card_points 归零。不设 NULL：列是 INT UNSIGNED NOT NULL，
-- 改可空要连带改 Go 侧的扫描与 JSON 输出，收益不抵风险；0 的语义是"这张卡不送积分"，
-- 与 points 卡（面值在 card_value，card_points 为补充赠送）区分得开。
--
-- 不可逆风险：这一刀会把 vip 卡的 card_points 全部清成 0，被清掉的值没有任何备份。
--   若某个环境在 0011 之后**手工**给 vip 卡配过赠送积分，那部分配置会一并丢失。
--   要保底就先备份：CREATE TABLE card_bak_0032 AS SELECT * FROM card;
-- 只前向。

UPDATE `card`
   SET `card_points` = 0
 WHERE `card_type` = 'vip' AND `card_points` > 0;
