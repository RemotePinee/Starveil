-- 0037_account_region.sql
--
-- 为什么加：后台「用户地区分布」要按省级地区聚合，而 account 上原来只有
-- registered_ip / last_login_ip（0009:56,58）——IP 没法直接 GROUP BY 出地区，
-- 按 IP 段猜省份又会把统计逻辑复制到每条 SQL 里。
-- region 是注册或最近一次登录时由 internal/platform/geoip 解析出的省级短名
-- （广东 / 北京 / 内蒙古 / 境外 / 内网 / 未知），只服务统计，不参与鉴权，
-- 也不对外下发到客户端。
--
-- 为什么默认值：默认 '' 而不是 NULL——写入路径在地区库缺失时写空串，
-- 聚合查询用 `region <> ''` 就能把「没解析过」的行排除，不必再处理 NULL 三值逻辑。
-- 历史数据（以及本次上线前注册的账号）全是 ''，需要分布数据时可以用脚本按
-- registered_ip / last_login_ip 批量回填；回填期间新写入的行不受影响。
--
-- 索引：idx_region 只服务后台那一条聚合
-- （WHERE deleted_at IS NULL AND region <> '' GROUP BY region）。
-- region 的基数最多三十几个，分组扫描的选择性足够，加索引后不必全表扫 account。
--
-- 不可逆风险：只追加列与索引，现有列和数据不动；account 在小站是十万行级，
-- ALTER 秒级完成，期间这张表短暂不可写（不可并发写）。
-- 回退只能再写一条 DROP COLUMN 的迁移（本文件不允许再改）。
-- 只前向。

ALTER TABLE `account`
  ADD COLUMN `region` VARCHAR(32) NOT NULL DEFAULT ''
    COMMENT '省级短名；注册/最近一次登录时解析，空=未解析' AFTER `last_login_ip`,
  ADD KEY `idx_region` (`region`);
