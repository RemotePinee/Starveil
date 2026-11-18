-- 每日播放次数：榜单的唯一热度来源。
--
-- 为什么单独一张表，而不是继续用 vod.hits：
--   `hits` 是采集带来的累计值，没有时间维度，日/周/月榜无法区分；
--   而"排行榜"的语义是**该时间窗内的播放次数**，必须按天累计再求和。
--
-- 口径：一次起播 = 一次播放（客户端在真正开始播放时上报一次）。
-- 不做"独立用户"去重：排行榜看的是播放量，防刷由接口频控负责。
CREATE TABLE IF NOT EXISTS vod_play_daily (
    vod_id INT UNSIGNED NOT NULL,
    day    DATE         NOT NULL,
    plays  INT UNSIGNED NOT NULL DEFAULT 0,
    PRIMARY KEY (vod_id, day),
    KEY idx_day_plays (day, plays)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
  COMMENT='每日播放次数：排行榜按天累计求和';

-- 用已有观看记录回填：play_log 一行 = 该账号看这部片的最近一次，
-- 日期取 updated_at。这是真实数据，不是造数；新库没有记录时表就是空的。
INSERT INTO vod_play_daily (vod_id, day, plays)
SELECT vod_id, DATE(updated_at), COUNT(*)
FROM play_log
GROUP BY vod_id, DATE(updated_at)
ON DUPLICATE KEY UPDATE plays = plays + VALUES(plays);
