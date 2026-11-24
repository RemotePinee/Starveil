-- 补一个缺失的配置键：filter_type_id（首页「新片预告」取片的分类）。
--
-- 后台「设置 → 基础 → 过滤分类 id」这个输入框一直在，但老库里从来没写入过这一行。
-- 而 SaveSettings 的白名单是「库里已存在的键」（这是刻意的：防止后台写进拼错的键），
-- 于是运营填了分类 id 点保存，后端回 400「未知配置项」，页面显示"保存失败"。
--
-- 该键语义：这些分类的片子会从片库列表 / 搜索 / 筛选分类树里隐藏，
-- 只在首页预告板块露出（多个用逗号分隔）。空串表示没配。

INSERT INTO `setting` (`key_name`, `value`) VALUES ('filter_type_id', '')
ON DUPLICATE KEY UPDATE `key_name` = `key_name`;
