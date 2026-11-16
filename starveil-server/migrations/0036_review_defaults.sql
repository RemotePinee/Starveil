-- 0036_review_defaults.sql
--
-- 为什么改：评论与留言的列默认值和各自的产品口径是反的。
--   1) comment.status 默认 'published'（0008:107-116 建表）：任何一处省略这一列
--      的写入，内容都直接对全网可见——审核形同虚设。
--   2) gbook.status 默认 'pending'（0008:119-126 建表）：留言是"先发后审"，
--      省略 status 的写入会永远卡在待审队列，用户看不到自己的留言。
--
-- 默认值只是兜底，写入路径已经显式指定：AddComment 写 'pending'、
-- AddGbook 写 'published'、弹幕两条写入路径（AddDanmaku / AddDanmakuFull）
-- 写 DanmakuStatusPending。改默认值是为了防止将来有人省略 status 时又回到旧行为：
-- 那种回退不会报错，只会在某天被人发现"评论突然不用审了"或"留言全都不见了"。
-- 弹幕的列默认值（1 = 正常可见）不在本次修改范围内：它的语义是 macCMS 兼容接口
-- 的一部分，写入侧已经强制待审，改默认值没有增益。
--
-- 不可逆风险：MODIFY 只改列定义与默认值，已有行的数据不动；ENUM 的三个值与
-- 现有取值完全一致，不会触发 1265 Data truncated。回退只能再写一条把默认值
-- 改回去的迁移（本文件不允许再改）。comment / gbook 在中小站是万级行，
-- ALTER 秒级完成，期间这两张表短暂不可写（不可并发写）。
-- 只前向。

ALTER TABLE `comment`
  MODIFY COLUMN `status` ENUM('pending','published','rejected') NOT NULL DEFAULT 'pending';

ALTER TABLE `gbook`
  MODIFY COLUMN `status` ENUM('pending','published','rejected') NOT NULL DEFAULT 'published';
