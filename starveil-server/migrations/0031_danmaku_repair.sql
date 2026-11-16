-- 0031_danmaku_repair.sql
--
-- 为什么改：0011 把 danmaku 按 mac_danmaku 重建时留了两处硬伤。
--   1) danmaku_color 建成了 VARCHAR(10)，旧表（0008）是 VARCHAR(16)。macCMS 下发的是
--      8 位 ARGB（#FFFFFF00 / #FF3366CC），10 字符装不下 → INSERT 报 1406 Data too long，
--      整个 0011 卡在 running（迁移器随后拒绝开机）。这里放宽到 VARCHAR(16)，与旧表一致。
--   2) 0011:39-42 的 INSERT...SELECT 只搬了 8 列，vod_sid / user_name / danmaku_type /
--      danmaku_ip / danmaku_send_time 全部落到列默认值。这里把**能找回的**补回去，
--      找不回的（来源列已随旧表 DROP）逐列写明原因，不编造数据。
--
-- 现状核对（0011:19-37 建成，之后 0012-0030 没有任何迁移再动过 danmaku 的列）：
--   danmaku_id / vod_id / vod_sid / vod_nid / user_id / user_name / danmaku_time /
--   danmaku_type / danmaku_color / danmaku_text / danmaku_ip / danmaku_send_time /
--   danmaku_status / danmaku_report —— 14 列齐全，**不需要 ADD COLUMN**，
--   缺的只是数据（下面第 2 步）。
--
-- 逐列结论：
--   user_name    可回填。user_id 就是旧表的 account_id（0011:40 原样搬过来），
--                JOIN account 取 username，截断到列宽 30。用户名后来被改过的行会得到
--                "现在的名字"而不是"当时发送的名字"，这一层无法复原，属于可接受的偏差。
--   vod_sid      留 0。旧 0008 的 danmaku 没有线路列，这个值从未存在过；0 表示单线路，
--                客户端按 sid=0 拉取也能命中（client_ops.go 的 ListDanmakuBySource）。
--   danmaku_type 留 0（滚动）。旧表没有类型列，滚动是唯一合理的默认。
--   danmaku_ip   留 0。旧表没存 IP，反推不出来；编一个 IP 比空着更糟——审核会据此认错人。
--   danmaku_send_time  留 0，原因见文件末尾「时间列为什么回填不了」。
--
-- 不可逆风险：MODIFY 与 UPDATE 都会重写 danmaku（InnoDB 的 ALTER 需要拷贝整表），
--   期间该表不可写。弹幕量级在十万级，预计秒级；回填的 user_name 无法回到回填前的空串状态
--   （要退回只能把整列的 '' 再写一遍，而那样也会抹掉新写入弹幕的真实用户名）。
-- 只前向。

-- ---------- 1) 颜色放宽到旧表的 16 字符 ----------
ALTER TABLE `danmaku`
  MODIFY COLUMN `danmaku_color` VARCHAR(16) NOT NULL DEFAULT '#FFFFFF'
  COMMENT '弹幕颜色，6 位 RGB 或 8 位 ARGB（#AARRGGBB），与 mac_danmaku 一致';

-- ---------- 2) user_name 回填（真实来源：account.username）----------
UPDATE `danmaku` d
  JOIN `account` a ON a.id = d.user_id
   SET d.user_name = LEFT(a.username, 30)
 WHERE d.user_name = '' AND d.user_id > 0;

-- user_id 为 0 的行是旧 CMS 兼容接口写进来的匿名弹幕（client_ops.go 的 AddDanmakuFull
-- 固定 user_id=0），没有账号可查，user_name 保持空串，客户端按默认昵称展示。

-- ---------- 时间列为什么回填不了 ----------
-- 期望的写法是 `UPDATE danmaku SET danmaku_send_time = UNIX_TIMESTAMP(created_at) WHERE danmaku_send_time = 0`，
-- 但**这张表没有 created_at 列**（0011:19-37 按 mac_danmaku 重建时没建这一列），
-- 而旧表 danmaku_legacy 已在 0011:44 DROP —— 库里已经不存在任何可信的发送时间来源，
-- 上面那条 UPDATE 执行起来只会是 1054 Unknown column 'created_at'。
--
-- 不拿自增 id 之类的东西凑一个时间戳：danmaku_send_time 会被 /api.php 的弹幕列表
-- 原样吐给客户端（DanmakuRow.danmaku_send_time），把 id 当 Unix 秒等于把 1970 年的
-- 假时间固化成对外契约，比留 0 更难排查。
--
-- 现状与影响：
--   - 新写入的弹幕都显式写 time.Now().Unix()（client_ops.go / danmaku_moderation.go），
--     时间维度对新数据有效；
--   - 0011 搬过来的历史行仍为 0，「按发送时间取最新」对这批行并列。后台审核队列
--     （admin_catalog.go 的 AdminListDanmaku）按 danmaku_id DESC 排序，不受影响；
--   - idx_status_time(danmaku_status, danmaku_send_time) 对历史行只剩状态前缀有用。
--
-- 如果某个环境的 0011 是卡在 INSERT（1406）那一步，说明 danmaku_legacy 还在、新表是空的，
-- 那种库本来就要求人工介入（迁移器拒绝开机）。要重搬就用下面这段，它才拿得到真实时间：
--   INSERT INTO danmaku (vod_id, vod_sid, vod_nid, user_id, user_name, danmaku_time,
--                        danmaku_type, danmaku_color, danmaku_text, danmaku_send_time, danmaku_status)
--   SELECT l.vod_id, 0, l.episode_no, l.account_id, LEFT(COALESCE(a.username,''),30), l.at_second,
--          0, COALESCE(NULLIF(l.color,''),'#FFFFFF'), l.content,
--          UNIX_TIMESTAMP(l.created_at), IF(l.status='published', 1, 0)
--     FROM danmaku_legacy l LEFT JOIN account a ON a.id = l.account_id;
