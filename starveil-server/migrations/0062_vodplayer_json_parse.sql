-- 播放器加「JSON 解析接口」：一条线路可以同时配两种解析入口。
--
-- 语义（两端各自取自己擅长的那个）：
--   parse_url      —— 网页型解析站：Web 端整页 iframe（苹果CMS 的 parse.js 同款）
--   parse_json_url —— 返回 JSON 的解析接口：App 用 HTTP 直取（能拿音轨/官方弹幕）
--
-- 两个都配时：App 优先 JSON、Web 优先网页；只配一个时各端按自己的能力降级。
-- 原来只有一个 parse_url，客户端却只读全站 player_info.parse2，
-- 于是"在后台给某条线路配了解析"其实从未生效。
ALTER TABLE vodplayer
    ADD COLUMN parse_json_url VARCHAR(255) NOT NULL DEFAULT '' AFTER parse_url;
