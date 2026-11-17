-- 0044_vodplayer_web_code.sql
--
-- 补齐苹果CMS vodplayer 的 Web 端字段。
--
-- 之前只做了 App 需要的三项（code/show_name/need_parse/parse_url），
-- 但苹果CMS 的播放器配置里还有两块是给 Web 端渲染用的：
--
--   code_file  /static/player/videojs.js
--              Web 播放页要加载的播放器脚本
--
--   code_js    MacPlayer.Html = '<iframe ... src="' + 地址 + '"></iframe>'; MacPlayer.Show();
--              把播放地址塞进 player 实例的模板代码，Web 端独占
--
-- App 完全不读这两列（它有自己的 Media3 渲染层），但缺了它们，
-- 同一个播放器配置没法同时喂给 Web 端和 App。
--
-- 另外补 target（目标窗口）与 des（备注），使字段与苹果CMS 后台一一对应：
--   target  _self = 当前窗口 / _blank = 新窗口（Web 端渲染 iframe 时用）
--   des     播放器简介，如 videojs.com

ALTER TABLE `vodplayer`
  ADD COLUMN `code_file` VARCHAR(255) NOT NULL DEFAULT ''
    COMMENT 'Web 播放器脚本路径，如 /static/player/videojs.js；App 不读'
    AFTER `parse_url`,
  ADD COLUMN `code_js` TEXT NULL
    COMMENT 'Web 播放器注入代码（MacPlayer.Html = ...）；App 不读'
    AFTER `code_file`,
  ADD COLUMN `target` VARCHAR(8) NOT NULL DEFAULT '_self'
    COMMENT '_self 当前窗口 / _blank 新窗口'
    AFTER `code_js`,
  ADD COLUMN `des` VARCHAR(255) NOT NULL DEFAULT ''
    COMMENT '播放器简介，如 videojs.com'
    AFTER `tip`;

-- 把已有行的备注留空即可：苹果CMS 的 des 是站点说明，迁移时没有可信来源，
-- 编一个反而会让运营以为是真的。
