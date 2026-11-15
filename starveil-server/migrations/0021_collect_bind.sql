-- 0021_collect_bind.sql
--
-- 采集分类绑定：对齐苹果 CMS 的 `application/extra/bind.php`。
--
-- 苹果 CMS 的做法（机型实测 vs.mnuk.cn）：
--   键 = `{cjflag}_{源分类id}`，值 = 本地 type_id；
--   采集时 `type_id = bind["cjflag_tid"]`，**取不到就让 type_id=0 并拒绝入库**，
--   从不按分类名去猜。cjflag 是采集站标识，同一源站一个，便于整站重绑。
--
-- 我们之前是「按 type_name 匹配本地分类名」，名字对不上就落到未分类，
-- 结果就是运营看到"采进来了但分类是错的/空的"。这里改成显式绑定。
CREATE TABLE IF NOT EXISTS `collect_bind` (
  `id` BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `source_id` BIGINT UNSIGNED NOT NULL COMMENT '采集源 id（collect_source.id）',
  `cjflag` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '采集站标识，同源站共用',
  `source_type_id` INT NOT NULL COMMENT '源站分类 id（接口里的 ty id）',
  `source_type_name` VARCHAR(100) NOT NULL DEFAULT '' COMMENT '源站分类名，仅展示',
  `local_type_id` INT NOT NULL COMMENT '本地分类 id（category.id）',
  `updated_at` DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_bind` (`source_id`, `source_type_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COMMENT='采集分类绑定';

-- 采集源上补 cjflag：苹果 CMS 的绑定键前缀就是它
ALTER TABLE `collect_source`
  ADD COLUMN `cjflag` VARCHAR(32) NOT NULL DEFAULT '' COMMENT '采集站标识，绑定键前缀';
