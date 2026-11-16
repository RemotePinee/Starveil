-- 0038_collect_align.sql
--
-- 采集源表对齐苹果 CMS 的 mac_collect。
--
-- 三处口径修正：
-- 1. api_type 语义对齐 collect_type：0=自动 / 1=XML / 2=JSON。
--    原表注释写的是「1 json / 2 xml」，与苹果CMS 正好相反，且代码从来不读它。
-- 2. api_url 由「资源站根地址」改为「完整采集地址」。
--    苹果CMS 的 cjurl 就是 https://站点/api.php/provide/vod/?key=xxx 这种完整串，
--    代码只追加 ac/pg/at，不再拼路径——原实现的拼接会把用户的地址拼成两遍。
-- 3. 补齐 mac_collect 里运营会用的三个字段：附加参数、数据操作、地址过滤、同步图片。
--
-- 历史数据处理：
-- - api_type=1 的老行原本表示 json，这里改成 2，避免升级后行为翻转。
-- - api_url 不以 http 开头或为空的行置 offline，等运营重新填。

ALTER TABLE `collect_source`
  MODIFY COLUMN `api_type` TINYINT(1) NOT NULL DEFAULT 0
    COMMENT '0 自动 / 1 XML / 2 JSON（对齐 macCMS collect_type）',
  MODIFY COLUMN `api_url` VARCHAR(512) NOT NULL DEFAULT ''
    COMMENT '完整采集地址，含 api.php/provide/vod/ 与 ?key=',
  ADD COLUMN `collect_param` VARCHAR(255) NOT NULL DEFAULT ''
    COMMENT '附加参数，原样拼在请求末尾，如 &ct=1',
  ADD COLUMN `filter_type` TINYINT(1) NOT NULL DEFAULT 1
    COMMENT '1 新增+更新 / 2 仅新增 / 3 仅更新（对齐 macCMS collect_filter）',
  ADD COLUMN `filter_from` VARCHAR(255) NOT NULL DEFAULT ''
    COMMENT '只保留这些播放器代码，逗号分隔；空表示不过滤',
  ADD COLUMN `sync_pic` TINYINT(1) NOT NULL DEFAULT 1
    COMMENT '1 跟随全局 / 2 开启 / 3 关闭（对齐 macCMS collect_sync_pic）';

-- 老数据：原来 api_type=1 的含义是 json，改到新口径的 2
UPDATE `collect_source` SET `api_type` = 2 WHERE `api_type` = 1;

-- 地址不合法的源先停用，避免采集任务反复失败
UPDATE `collect_source` SET `status` = 'offline'
  WHERE `api_url` NOT LIKE 'http%' OR `api_url` = '';

-- 空地址的示例行直接删掉：留着只会让人以为配好了
DELETE FROM `collect_source` WHERE `api_url` = '';
