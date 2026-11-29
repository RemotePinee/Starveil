-- 0088_multi_source_lines.sql
--
-- 多源同剧归并：把「一个源一行 vod」升级成「一个作品 vod + 多条源绑定 + 多条稳定线路」。
--
-- 为什么现在做：vod 的唯一键是 (source_site_id, source_vod_id)，每个源条目各占一行，
-- 同一部剧在 N 个源里就是 N 张卡；detail 的 vod_play_list 只来自本行，
-- 用户切不了源。合并又不能只改数据：vod_episode 的唯一键是
-- (vod_id, source_index, episode_no)，两个源都写 sid=0 会互擦线路，
-- play_log.source_index / danmaku.vod_sid 又按 sid 记位置。
-- 所以先把「源绑定」和「线路」两张表立起来，再谈合并与回填。
--
-- 本文件只建结构，不搬数据。存量回填、合并、拆分、重排都是独立的 command/接口，
-- 原因：迁移器逐条执行、失败会卡 running 拒绝开机（见 platform/migrate 的包注释），
-- 32 万 vod 的回填不能和启动路径绑在一起。
--
-- 关键取舍：
--   1) vod.uk_source 保留不动。合并时旧行 source_site_id 置 0、source_vod_id 置 NULL
--      （唯一索引允许多个 NULL），采集改走 vod_source 并跟 merged_into。
--      这样首个迁移不需要放宽/删除唯一键，没有「键已删、回填未完成」的窗口期。
--      canonical vod 行上的 source_* 原样保留，同时也在 vod_source 里留一行：
--      sources_count 与统一读路径都按 vod_source 数，不能漏掉主源。
--   2) 不扩 vod_episode.source_index 的 TINYINT（列宽上限 255）。1100 万行重建会锁写数分钟，
--      收益只有 sid>255；改为分配器硬上限 sid<200，200..255 保留给重排哨兵与余量。
--      注意：重排不能用 +1000 之类的临时偏移——TINYINT 直接溢出；见 vod_line 段说明。
--   3) 过渡期（强制升级前）vod_play_list 必须包含全部 vod_line、按 sid 升序、
--      sid 在 vod 内稠密 0..n-1：老客户端传的是「数组下标」，新客户端传 sid，
--      只有两者始终相等才不串线。退役线保留行、不给号段留洞，合并只做 max+1 追加。
--   4) legacy_sparse 是存量豁免：迁移前就可能存在稀疏 sid（ParsePlaySources 对
--      解析不出集的源会跳号）。这些 vod 不自动重编号，标记后排除自动合并、
--      排除稠密断言，由后台重排工具人工处理；不标记的话契约在存量上就是假的。
--
-- 回滚：DROP TABLE vod_merge_candidate, vod_merge_log, vod_line, vod_source；
--       ALTER TABLE vod DROP COLUMN merged_into, DROP COLUMN legacy_sparse,
--       DROP INDEX idx_vod_legacy。
--       回填跑过之后，vod_source 里的绑定可由 vod.source_site_id/source_vod_id 重建；
--       已合并行只能靠 vod_merge_log.sid_map / refs_moved 还原——所以合并上线前不要回滚本迁移。

-- ---------- 1) vod：合并目标与存量豁免标记 ----------
--
-- merged_into 只存「直接目标」，且合并时 flatten 到根（A→B 且 B→C 时写 A→C），
-- 读路径因此不需要递归。软删仍用 deleted_at，merged_into 只回答「去了哪」。
-- legacy_sparse 见文件头第 4 条，后台「待重排」列表按 (legacy_sparse, id) 扫。
--
-- 32 万行加两列一键：5.7 会重建或 INPLACE，视版本而定；放维护窗口执行，
-- 迁移器同一批里没有其它重量级 DDL。
ALTER TABLE `vod`
  ADD COLUMN `merged_into` INT UNSIGNED NULL DEFAULT NULL
    COMMENT '合并目标 vod.id；链已 flatten 到根，NULL=未合并' AFTER `deleted_at`,
  ADD COLUMN `legacy_sparse` TINYINT(1) NOT NULL DEFAULT 0
    COMMENT '存量稀疏 sid：排除自动合并与稠密断言，人工重排后清 0' AFTER `merged_into`,
  ADD KEY `idx_vod_legacy` (`legacy_sparse`, `id`);

-- ---------- 2) vod_source：源绑定 ----------
--
-- 一个 vod 可以有多个源绑定（跨源合并后），一个源条目只属于一个 vod。
-- 唯一键沿用 vod 上的 (source_site_id, source_vod_id)，所以回填是「原样搬」：
-- INSERT ... SELECT id, source_site_id, source_vod_id FROM vod WHERE source_vod_id IS NOT NULL。
--
-- status=duplicate 是同源重复别名：同一 source_site_id 内强匹配到已存在的主绑定，
-- 不新建作品、不追加线路，只在这里留一条指向 duplicate_of（主绑定 vod_source.id）的记录，
-- 供采集幂等与后台只读展示。它不参与 lines/线路合并。
--
-- priority 只决定「主源元数据归属」（数值小优先），不参与 vod_play_list 排序：
-- 过渡期列表顺序锁死 sid 升序。
-- source_updated_at 从 vod 搬到这里：每个源有自己的更新时间，合并后仍要分别判断
-- 「这个源有没有变」，vod 上那一列只保留主源值。
CREATE TABLE IF NOT EXISTS `vod_source` (
  `id`              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `vod_id`          INT UNSIGNED    NOT NULL COMMENT '归属作品 vod.id',
  `source_site_id`  INT UNSIGNED    NOT NULL COMMENT '采集源 collect_source.id',
  `source_vod_id`   VARCHAR(64)     NOT NULL COMMENT '源站条目 id（与 source_site_id 构成源键）',
  `status`          ENUM('active','duplicate') NOT NULL DEFAULT 'active'
                    COMMENT 'active=参与线路；duplicate=同源重复别名，只读',
  `duplicate_of`    BIGINT UNSIGNED NULL DEFAULT NULL COMMENT 'status=duplicate 时指向主绑定 vod_source.id',
  `priority`        INT             NOT NULL DEFAULT 100 COMMENT '主源元数据优先级，数值小优先；不参与播放列表排序',
  `source_updated_at` DATETIME(3)   NULL DEFAULT NULL COMMENT '该源最近一次成功采集时间',
  `created_at`      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at`      DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_source` (`source_site_id`, `source_vod_id`),
  KEY `idx_vod_source` (`vod_id`, `source_site_id`),
  KEY `idx_vod_priority` (`vod_id`, `priority`),
  KEY `idx_duplicate_of` (`duplicate_of`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='源绑定：源条目 ↔ 作品';

-- ---------- 3) vod_line：线路 ----------
--
-- 一行 = 一条线路（源站的 vod_play_from 标签）。sid 就是客户端看的线路号，
-- 也是 vod_episode.source_index 与 danmaku.vod_sid 的值，一旦分配不再改：
--   · 合并只追加：副源从 canonical 的 max(sid)+1 起分配，不重排；
--   · 退役只改 status，不删行、不回收 sid，稠密 0..n-1 因此稳定成立；
--   · 拆分回原 vod 恢复原 sid；拆入别的 vod 按 max(sid)+1 追加。
-- 上限 sid<200 由分配器保证（不是列约束）：vod_episode.source_index 与 danmaku.vod_sid
-- 都是 TINYINT（上限 255），200..255 是余量，也是重排的哨兵区。
--
-- 重排（legacy_sparse 修好、人工重编号）不能靠「临时 +1000 偏移」：TINYINT 装不下。
-- 正确做法是按置换环搬运，用哨兵 sid=255 破环：整条 sid 的剧集先挪到 255，
-- 再按环依次落位；每条 UPDATE 的目标号在那一刻都是空的，uk_ep 不会中途 1062。
-- 同一事务里同步 vod_line.sid、play_log.source_index、danmaku.vod_sid。
--
-- status 只有 ready / retired 两个人工状态。「这条线现在有没有可播集」由
-- vod_episode.status 推导，不落列：存第二份真相就要在每次写集时同步维护，漏一次就永久漂。
--
-- from_code 不能叫 `from`（MySQL 保留字，每条查询都要反引号）；对外契约字段仍是 from。
-- from_key 是唯一的生成列：源站常有不带标签的线路，同一源两条空标签线路直接进
-- UNIQUE(vod_id, source_site_id, from_code) 会 1062；把空标签按 sid 变形成 @sid，
-- 有标签按标签去重，两边都不误伤。与 0042 的 danmaku.dedupe_key 是同一手法。
CREATE TABLE IF NOT EXISTS `vod_line` (
  `vod_id`         INT UNSIGNED    NOT NULL,
  `sid`            TINYINT UNSIGNED NOT NULL COMMENT 'vod 内线路号：0..n-1 稠密，合并 max+1，退役不回收，上限 <200',
  `source_site_id` INT UNSIGNED    NOT NULL COMMENT '线路来自哪个采集源',
  `from_code`      VARCHAR(32)     NOT NULL DEFAULT '' COMMENT '源站线路标识 vod_play_from；空=源站没给标签',
  `from_key`       VARCHAR(32)     GENERATED ALWAYS AS (IF(`from_code` = '', CONCAT('@', `sid`), `from_code`)) STORED
                   COMMENT '仅用于唯一索引：空标签按 sid 区分',
  `status`         ENUM('ready','retired') NOT NULL DEFAULT 'ready'
                   COMMENT 'ready=可播；retired=人工下线（仍下发空线路，不回收 sid）',
  `created_at`     DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at`     DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`vod_id`, `sid`),
  UNIQUE KEY `uk_source_from` (`vod_id`, `source_site_id`, `from_key`),
  KEY `idx_line_source` (`source_site_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='线路：vod 内稳定 sid ↔ 源站线路';

-- ---------- 4) vod_merge_log：合并记录（拆分与审计的唯一依据） ----------
--
-- 一次请求可以合并多个源条目，每对 (target, merged) 一行：拆分接口按 merge_id 反推
-- 单对 vod 的搬运范围，批量合并回滚也不会「一拆全拆」。
-- request_id 幂等：按钮双击/网络重试用同一个 request_id，第二写撞 uk_request_vod，
-- 应用层按「已合并」返回，不产生第二条审计和第二次搬运。
-- sid_map：旧 vid:sid → 目标 vid:sid（含被重编号的副源线路）。
-- refs_moved：各引用表实际搬运/去重行数，拆分时用来核对与还原个人数据。
-- hits 是热度快照，只审计不回滚（播放是历史事实）。
CREATE TABLE IF NOT EXISTS `vod_merge_log` (
  `id`            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `request_id`    CHAR(36)        NOT NULL COMMENT '幂等键，应用生成',
  `target_vod_id` INT UNSIGNED    NOT NULL,
  `merged_vod_id` INT UNSIGNED    NOT NULL,
  `sid_map`       JSON            NULL COMMENT '{"旧sid": 新sid}，含重编号的副源线路',
  `refs_moved`    JSON            NULL COMMENT '{"favorite":n,"play_log":n,...} 实际搬运/去重行数',
  `hits_before`   INT UNSIGNED    NOT NULL DEFAULT 0,
  `hits_after`    INT UNSIGNED    NOT NULL DEFAULT 0,
  `operator`      VARCHAR(64)     NOT NULL DEFAULT '' COMMENT '后台操作员',
  `split_at`      DATETIME(3)     NULL DEFAULT NULL COMMENT '拆分时间；NULL=仍处于合并态',
  `split_operator` VARCHAR(64)    NOT NULL DEFAULT '' COMMENT '拆分操作员',
  `created_at`    DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_request_vod` (`request_id`, `merged_vod_id`),
  KEY `idx_target` (`target_vod_id`, `created_at`),
  KEY `idx_merged` (`merged_vod_id`),
  KEY `idx_split` (`split_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='合并记录：一对 target/merged 一行，拆分与审计依据';

-- ---------- 5) vod_merge_candidate：候选（跨源合并 / 同源别名） ----------
--
-- 落表而不是每次实时算：32 万行的同名分组扫描不能挂在后台列表刷新上，
-- 而且候选需要「已处理/已拒绝」状态，否则同一对会在每次扫描后重复出现。
-- kind=cross 走合并；kind=same 只建 vod_source 别名，不提供线路合并。
-- vod_a_id < vod_b_id 由应用写入时保证，uk 因此不受入参顺序影响。
-- evidence 记录命中的字段与分数（片名归一、年份、分类根、演员/导演交集、集数），
-- 人工复核时不用再猜为什么被判定为候选。
CREATE TABLE IF NOT EXISTS `vod_merge_candidate` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  `kind`        ENUM('cross','same') NOT NULL COMMENT 'cross=跨源合并候选；same=同源重复别名候选',
  `vod_a_id`    INT UNSIGNED    NOT NULL COMMENT '两个 vod 中较小的 id',
  `vod_b_id`    INT UNSIGNED    NOT NULL COMMENT '两个 vod 中较大的 id',
  `score`       TINYINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '匹配置信度 0-100',
  `evidence`    JSON            NULL COMMENT '命中字段与各自取值，供人工复核',
  `run_id`      CHAR(36)        NULL DEFAULT NULL COMMENT '扫描批次，便于整批回滚/重算',
  `status`      ENUM('pending','auto_merged','manual_merged','rejected') NOT NULL DEFAULT 'pending',
  `decided_by`  VARCHAR(64)     NOT NULL DEFAULT '',
  `decided_at`  DATETIME(3)     NULL DEFAULT NULL,
  `reason`      VARCHAR(255)    NOT NULL DEFAULT '',
  `created_at`  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  `updated_at`  DATETIME(3)     NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_candidate` (`kind`, `vod_a_id`, `vod_b_id`),
  KEY `idx_status_score` (`status`, `score`),
  KEY `idx_run` (`run_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='归并候选：复核、拒绝与批次追踪';
