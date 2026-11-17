-- 0049_danmaku_report_column.sql
--
-- 补两处 0048 漏掉的尾巴。
--
-- 1) 删 danmaku_report ---------------------------------------------------
--
-- 0048 删了 report_count / report_at，但举报功能的第三个列 danmaku_report
-- 还留着：它是 0011 建表时就带的「被举报次数」，比后两个更早，同样从来没有过
-- 读写——Go 后端、后台弹幕审核页、迁移回填都不碰它。
--
-- 为什么现在删：举报整条线（客户端入口、服务端接口、后台按举报排序）都不存在，
-- 只留一个恒为 0 的计数列，后来的人会以为"举报已经做了一半"，照着它写排序或
-- 风控，拿到的永远是 0。真要补，加列是两行 DDL。
--
-- 安全性：MEDIUMINT UNSIGNED NOT NULL DEFAULT 0 且无写入，删了不丢数据。
ALTER TABLE `danmaku`
  DROP COLUMN `danmaku_report`;

-- 2) 颜色列注释跟上现状 ------------------------------------------------
--
-- 0031 写这句注释时，这张表确实还在跟 mac_danmaku 对齐，颜色宽度也按对方的
-- 16 字符算。现在表已经独立（表注释见 0048），这句话只会误导后来的人
-- 去 macCMS 里找一个早已不存在的同步关系。
ALTER TABLE `danmaku`
  MODIFY COLUMN `danmaku_color` VARCHAR(16) NOT NULL DEFAULT '#FFFFFF'
  COMMENT '弹幕颜色：#RRGGBB 或 #AARRGGBB';
