-- 0043_vodplayer.sql
--
-- 播放器配置表，对齐苹果CMS 的 application/extra/vodplayer.php。
--
-- 苹果CMS 的链路：vod_play_from 里的标签 → 查 vodplayer 里 from 相同的那项
-- → show 是显示名，ps=1 时用 parse 拼解析地址，ps=0 直接播。
--
-- 之前我们只有一套全局 player_info（parse2/features），不分线路：一条线路要解析、
-- 另一条直链，没法分别表达。这张表把「线路」和「怎么播」重新绑回去。
--
-- 字段与苹果CMS 一一对应，多出来的只有 status 的枚举写法与 created_at：
--   from     → code        （唯一标识，vod_episode.source_name 存的就是它）
--   show     → show_name   （客户端线路 tab 显示的名字）
--   ps       → need_parse  （1 = 走解析，0 = 直链直接播）
--   parse    → parse_url   （need_parse=1 时前置拼在播放地址上）
--   sort/tip → 同名同义

CREATE TABLE IF NOT EXISTS `vodplayer` (
  `id`         INT UNSIGNED NOT NULL AUTO_INCREMENT,
  `code`       VARCHAR(32)  NOT NULL DEFAULT ''
    COMMENT '播放器标识，对应 vod_play_from 的标签，也是 vod_episode.source_name 的值',
  `show_name`  VARCHAR(64)  NOT NULL DEFAULT ''
    COMMENT '客户端线路 tab 的显示名；留空时客户端回落显示 code',
  `need_parse` TINYINT(1)   NOT NULL DEFAULT 0
    COMMENT '1 = 需要解析（用 parse_url 拼地址），0 = 直链直接播放',
  `parse_url`  VARCHAR(255) NOT NULL DEFAULT ''
    COMMENT '解析地址前缀，need_parse=1 时与播放地址拼接',
  `tip`        VARCHAR(255) NOT NULL DEFAULT ''
    COMMENT '线路下方的提示文案，可为空',
  `sort`       INT          NOT NULL DEFAULT 0,
  `status`     ENUM('published','offline') NOT NULL DEFAULT 'published',
  `created_at` DATETIME(3)  NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_vodplayer_code` (`code`),
  KEY `idx_vodplayer_status_sort` (`status`, `sort`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='播放器配置（对齐苹果CMS vodplayer）';

-- 种子：苹果CMS 那套默认播放器。只补不覆盖——
-- 运营已经改过的行（比如把 hema 的显示名改成「河马短剧」）不会被迁移打回。
INSERT INTO `vodplayer` (`code`, `show_name`, `need_parse`, `parse_url`, `sort`, `status`, `tip`)
VALUES
  ('dplayer',  'DPlayer-H5播放器', 0, '',                                  908, 'published', '无需安装任何插件'),
  ('videojs',  'videojs-H5播放器', 1, '',                                  907, 'published', '无需安装任何插件'),
  ('iva',      'iva-H5播放器',     0, '',                                  906, 'published', '无需安装任何插件'),
  ('iframe',   'iframe外链数据',   0, '',                                  905, 'published', ''),
  ('link',     '外链数据',         0, '',                                  904, 'published', ''),
  ('swf',      'Flash文件',        0, '',                                  903, 'published', ''),
  ('flv',      'Flv文件',          0, '',                                  902, 'published', ''),
  ('iqym3u8',  'iqym3u8播放器',    0, '',                                  800, 'published', ''),
  ('modum3u8', '魔都云',           1, 'https://jiexi.moduzyjx.com/?url=',    8, 'published', ''),
  ('hema',     'hema',             1, '',                                    6, 'published', ''),
  ('ncat',     '星幕高清',         1, '',                                    5, 'published', ''),
  ('hongguo',  'hongguo',          1, '',                                    4, 'published', ''),
  ('jlm3u8',   '巨量m3u8',         1, '',                                    3, 'published', ''),
  ('jlplayer', '巨量',             1, '',                                    2, 'published', ''),
  ('wsym3u8',  'wsy',              1, '',                                    1, 'published', ''),
  ('youku',    '优酷',             1, '',                                    0, 'published', ''),
  ('qq',       '腾讯',             1, '',                                    0, 'published', ''),
  ('qiyi',     '爱奇艺',           1, '',                                    0, 'published', ''),
  ('mgtv',     '芒果',             1, '',                                    0, 'published', ''),
  ('bilibili', 'B站',              1, '',                                    0, 'published', '')
ON DUPLICATE KEY UPDATE `code` = `code`;
