-- 0046_category_from_applecms.sql
--
-- 把苹果 CMS 后台现有的分类树与本机采集绑定照搬过来。
--
-- 数据来源（2026-11-17 取自 vs.mnuk.cn 的 mac_type 与 application/extra/bind.php）：
--   10 个一级分类 + 80 个二级分类，共 90 条
--   shortplay 这个源（md5=bf96b493…）的 88 条绑定
--
-- 照搬而不是自己设计，是因为采集回来的 tid 是源站的分类 id，
-- 绑定关系必须和源站对得上，否则入库时全部判为未绑定被跳过。
--
-- 建表思路：
--   1. category.source_type_id 临时存苹果的 type_id 当锚点（有 UNIQUE，一对一）
--   2. collect_bind 用它 JOIN 出本地的 local_type_id
--   3. 最后把 source_type_id 清空——真正的绑定在 collect_bind 里，
--      这个字段留空才不会和「资源站分类 id」的原始语义打架

-- 清掉示例分类与手工造的测试数据；指向旧 id 的影片置 0，重新采集时按绑定落位
UPDATE `vod` SET `category_id` = 0;
DELETE FROM `category`;

-- ---------- 一级分类 ----------
INSERT INTO `category` (`parent_id`, `name`, `sort`, `source_type_id`) VALUES
  (0, '电影',        1,   '1'),
  (0, '剧集',        2,   '2'),
  (0, '动漫',        3,   '3'),
  (0, '综艺纪录',    4,   '4'),
  (0, 'BiliBili',    5,   '20'),
  (0, 'Netflix',     6,   '29'),
  (0, '红果真人剧',  100, '71'),
  (0, '红果漫剧',    101, '72'),
  (0, '红果AI剧',    102, '73'),
  (0, '河马短剧',    103, '21');

-- ---------- 二级分类 ----------
-- 电影
INSERT INTO `category` (`parent_id`, `name`, `sort`, `source_type_id`)
SELECT p.id, v.name, v.sort, v.tid FROM (
  SELECT '6' tid, '动作' name, 1 sort UNION ALL
  SELECT '7', '喜剧', 2 UNION ALL
  SELECT '8', '剧情', 3 UNION ALL
  SELECT '9', '动画', 4 UNION ALL
  SELECT '10', '恐怖', 5
) v JOIN `category` p ON p.source_type_id = '1';

-- 剧集
INSERT INTO `category` (`parent_id`, `name`, `sort`, `source_type_id`)
SELECT p.id, v.name, v.sort, v.tid FROM (
  SELECT '120' tid, '爱情' name, 0 sort UNION ALL
  SELECT '13', '国产剧', 1 UNION ALL
  SELECT '14', '剧情', 2 UNION ALL
  SELECT '15', '欧美剧', 3 UNION ALL
  SELECT '47', '日本剧', 5 UNION ALL
  SELECT '46', '喜剧', 6
) v JOIN `category` p ON p.source_type_id = '2';

-- 动漫
INSERT INTO `category` (`parent_id`, `name`, `sort`, `source_type_id`)
SELECT p.id, v.name, v.sort, v.tid FROM (
  SELECT '52' tid, '国产动漫' name, 0 sort UNION ALL
  SELECT '53', '日韩动漫', 0 UNION ALL
  SELECT '54', '动画', 0 UNION ALL
  SELECT '55', '剧情', 0 UNION ALL
  SELECT '56', '喜剧', 0
) v JOIN `category` p ON p.source_type_id = '3';

-- 综艺纪录
INSERT INTO `category` (`parent_id`, `name`, `sort`, `source_type_id`)
SELECT p.id, v.name, v.sort, v.tid FROM (
  SELECT '48' tid, '大陆综艺' name, 0 sort UNION ALL
  SELECT '51', '纪录片', 0 UNION ALL
  SELECT '121', '综艺', 0 UNION ALL
  SELECT '122', '音乐', 0 UNION ALL
  SELECT '49', '日韩综艺', 3 UNION ALL
  SELECT '50', '真人秀', 5
) v JOIN `category` p ON p.source_type_id = '4';

-- Netflix
INSERT INTO `category` (`parent_id`, `name`, `sort`, `source_type_id`)
SELECT p.id, v.name, v.sort, v.tid FROM (
  SELECT '30' tid, '剧集' name, 0 sort UNION ALL
  SELECT '31', '电影', 0 UNION ALL
  SELECT '123', '动漫', 0 UNION ALL
  SELECT '124', '综艺', 0
) v JOIN `category` p ON p.source_type_id = '29';

-- 河马短剧
INSERT INTO `category` (`parent_id`, `name`, `sort`, `source_type_id`)
SELECT p.id, v.name, v.sort, v.tid FROM (
  SELECT '25' tid, '都市豪门' name, 0 sort UNION ALL
  SELECT '26', '甜宠言情', 0 UNION ALL
  SELECT '27', '家庭亲情', 0 UNION ALL
  SELECT '28', '逆袭爽剧', 0 UNION ALL
  SELECT '38', '古装仙侠', 0 UNION ALL
  SELECT '39', '复仇虐渣', 0 UNION ALL
  SELECT '44', '悬疑推理', 18 UNION ALL
  SELECT '45', '奇幻脑洞', 19 UNION ALL
  SELECT '43', '重生逆袭', 20
) v JOIN `category` p ON p.source_type_id = '21';

-- 红果真人剧（29 个）
INSERT INTO `category` (`parent_id`, `name`, `sort`, `source_type_id`)
SELECT p.id, v.name, v.sort, v.tid FROM (
  SELECT '74' tid, '悬疑' name, 1 sort UNION ALL
  SELECT '75', '宫斗', 2 UNION ALL
  SELECT '76', '脑洞', 3 UNION ALL
  SELECT '77', '青春', 4 UNION ALL
  SELECT '78', '动作', 5 UNION ALL
  SELECT '79', '喜剧', 6 UNION ALL
  SELECT '80', '古言', 7 UNION ALL
  SELECT '81', '抗战', 8 UNION ALL
  SELECT '82', '灵异', 9 UNION ALL
  SELECT '83', '仙侠', 10 UNION ALL
  SELECT '84', '玄幻', 11 UNION ALL
  SELECT '85', '奇幻', 12 UNION ALL
  SELECT '86', '现言', 13 UNION ALL
  SELECT '87', '年代爱情', 14 UNION ALL
  SELECT '88', '民国爱情', 15 UNION ALL
  SELECT '89', '志怪', 16 UNION ALL
  SELECT '90', '战神', 17 UNION ALL
  SELECT '91', '权谋', 18 UNION ALL
  SELECT '92', '女性成长', 19 UNION ALL
  SELECT '93', '科幻', 20 UNION ALL
  SELECT '94', '法律', 21 UNION ALL
  SELECT '95', '刑侦', 22 UNION ALL
  SELECT '96', '求生', 23 UNION ALL
  SELECT '97', '武侠', 24 UNION ALL
  SELECT '98', '种田', 25 UNION ALL
  SELECT '99', '恐怖', 26 UNION ALL
  SELECT '100', '商战', 27 UNION ALL
  SELECT '101', '家国情怀', 28 UNION ALL
  SELECT '102', '民国传奇', 29
) v JOIN `category` p ON p.source_type_id = '71';

-- 红果漫剧（8 个）
INSERT INTO `category` (`parent_id`, `name`, `sort`, `source_type_id`)
SELECT p.id, v.name, v.sort, v.tid FROM (
  SELECT '103' tid, '剧情' name, 1 sort UNION ALL
  SELECT '104', '奇幻', 2 UNION ALL
  SELECT '105', '玄幻', 3 UNION ALL
  SELECT '106', '末世', 4 UNION ALL
  SELECT '107', '脑洞', 5 UNION ALL
  SELECT '108', '豪门', 6 UNION ALL
  SELECT '109', '科幻', 7 UNION ALL
  SELECT '110', '冒险', 8
) v JOIN `category` p ON p.source_type_id = '72';

-- 红果AI剧（8 个）
INSERT INTO `category` (`parent_id`, `name`, `sort`, `source_type_id`)
SELECT p.id, v.name, v.sort, v.tid FROM (
  SELECT '111' tid, '剧情' name, 1 sort UNION ALL
  SELECT '112', '奇幻', 2 UNION ALL
  SELECT '113', '玄幻', 3 UNION ALL
  SELECT '114', '末世', 4 UNION ALL
  SELECT '115', '脑洞', 5 UNION ALL
  SELECT '116', '豪门', 6 UNION ALL
  SELECT '117', '科幻', 7 UNION ALL
  SELECT '118', '冒险', 8
) v JOIN `category` p ON p.source_type_id = '73';

-- ---------- 采集绑定 ----------
--
-- 苹果 CMS 的 bind.php 是 `md5(采集地址)_源分类id => 苹果type_id`。
-- 这里换成 Starveil 的 (source_id, source_type_id) => local_type_id，
-- local_type_id 用上面的 source_type_id 锚点 JOIN 出来。
--
-- 源分类 id 1-88 的对应关系照搬 vs.mnuk.cn 的 bind.php，一条不改。
INSERT INTO `collect_bind` (`source_id`, `source_type_id`, `local_type_id`)
SELECT 1, v.tid, c.id FROM (
  SELECT 1 tid, 25 apple UNION ALL
  SELECT 2, 26 UNION ALL
  SELECT 3, 27 UNION ALL
  SELECT 4, 28 UNION ALL
  SELECT 5, 38 UNION ALL
  SELECT 6, 39 UNION ALL
  SELECT 7, 43 UNION ALL
  SELECT 8, 44 UNION ALL
  SELECT 9, 45 UNION ALL
  SELECT 10, 71 UNION ALL
  SELECT 11, 72 UNION ALL
  SELECT 12, 73 UNION ALL
  SELECT 13, 74 UNION ALL
  SELECT 14, 75 UNION ALL
  SELECT 15, 76 UNION ALL
  SELECT 16, 77 UNION ALL
  SELECT 17, 78 UNION ALL
  SELECT 18, 79 UNION ALL
  SELECT 19, 80 UNION ALL
  SELECT 20, 81 UNION ALL
  SELECT 21, 82 UNION ALL
  SELECT 22, 83 UNION ALL
  SELECT 23, 84 UNION ALL
  SELECT 24, 85 UNION ALL
  SELECT 25, 86 UNION ALL
  SELECT 26, 87 UNION ALL
  SELECT 27, 88 UNION ALL
  SELECT 28, 89 UNION ALL
  SELECT 29, 90 UNION ALL
  SELECT 30, 91 UNION ALL
  SELECT 31, 92 UNION ALL
  SELECT 32, 93 UNION ALL
  SELECT 33, 94 UNION ALL
  SELECT 34, 95 UNION ALL
  SELECT 35, 96 UNION ALL
  SELECT 36, 97 UNION ALL
  SELECT 37, 98 UNION ALL
  SELECT 38, 99 UNION ALL
  SELECT 39, 100 UNION ALL
  SELECT 40, 101 UNION ALL
  SELECT 41, 102 UNION ALL
  SELECT 42, 103 UNION ALL
  SELECT 43, 104 UNION ALL
  SELECT 44, 105 UNION ALL
  SELECT 45, 106 UNION ALL
  SELECT 46, 107 UNION ALL
  SELECT 47, 108 UNION ALL
  SELECT 48, 109 UNION ALL
  SELECT 49, 110 UNION ALL
  SELECT 50, 111 UNION ALL
  SELECT 51, 112 UNION ALL
  SELECT 52, 113 UNION ALL
  SELECT 53, 114 UNION ALL
  SELECT 54, 115 UNION ALL
  SELECT 55, 116 UNION ALL
  SELECT 56, 117 UNION ALL
  SELECT 57, 118 UNION ALL
  SELECT 58, 2 UNION ALL
  SELECT 59, 14 UNION ALL
  SELECT 60, 13 UNION ALL
  SELECT 61, 15 UNION ALL
  SELECT 62, 46 UNION ALL
  SELECT 63, 47 UNION ALL
  SELECT 64, 120 UNION ALL
  SELECT 65, 1 UNION ALL
  SELECT 66, 8 UNION ALL
  SELECT 67, 7 UNION ALL
  SELECT 68, 6 UNION ALL
  SELECT 69, 9 UNION ALL
  SELECT 70, 10 UNION ALL
  SELECT 71, 3 UNION ALL
  SELECT 72, 54 UNION ALL
  SELECT 73, 52 UNION ALL
  SELECT 74, 55 UNION ALL
  SELECT 75, 53 UNION ALL
  SELECT 76, 56 UNION ALL
  SELECT 77, 4 UNION ALL
  SELECT 78, 50 UNION ALL
  SELECT 79, 51 UNION ALL
  SELECT 80, 48 UNION ALL
  SELECT 81, 121 UNION ALL
  SELECT 82, 122 UNION ALL
  SELECT 83, 49 UNION ALL
  SELECT 84, 29 UNION ALL
  SELECT 85, 31 UNION ALL
  SELECT 86, 30 UNION ALL
  SELECT 87, 123 UNION ALL
  SELECT 88, 124
) v JOIN `category` c ON c.source_type_id = v.apple;

-- 锚点用完就清掉：真正的绑定在 collect_bind 里，
-- 留着会让「资源站分类 id」这个字段名与实际语义矛盾
UPDATE `category` SET `source_type_id` = NULL;
