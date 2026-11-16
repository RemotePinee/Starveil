-- 0041_member_plan_price_yuan.sql
--
-- 套餐售价的单位从「分」改成「元」，并保留两位小数。
--
-- 原来存的是 price_cents（分），后台要运营填 3000 才等于 30.00 元——
-- 这个换算放在人身上必然出错：填 30 会变成 0.30 元，客户端又四舍五入成 0 元，
-- 整档直接不显示，运营看到的是"填了价却没出来"。
--
-- 改成 DECIMAL(10,2) 的元：填 30 就是 30.00 元，填 29.9 就是 29.90 元。
-- 用 DECIMAL 而不是 DOUBLE：金额要精确到分，浮点累加会在对账时差几分。
--
-- 换算：cents / 100。

ALTER TABLE `member_plan`
  ADD COLUMN `price_yuan` DECIMAL(10,2) NOT NULL DEFAULT 0.00
    COMMENT '售价，单位「元」：30.00 = 30 元'
    AFTER `days`;

UPDATE `member_plan` SET `price_yuan` = ROUND(`price_cents` / 100, 2);

ALTER TABLE `member_plan` DROP COLUMN `price_cents`;
