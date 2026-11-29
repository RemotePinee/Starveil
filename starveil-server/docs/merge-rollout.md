# 多源归并：上线顺序、回滚与恢复

本文件只写操作顺序与恢复口径。设计取舍见 `migrations/0088_multi_source_lines.sql` 与
`internal/repo/mysql/collect_match.go` 的注释。

## 1. 上线顺序（不可打乱）

1. **迁移**（维护窗口）：`0001`…`0091`。0089 会给 `vod` 加 STORED 生成列
   `name_norm` 并建索引，32 万行会重建一次；0088 加 `vod` 两列也要重建。
   这一批全是 DDL，失败会卡在 `running` 并拒绝开机，先确认窗口。
2. **部署代码**：读路径已带回落（`vod_line` 为空时读 `vod_episode`），
   回填未完成前详情页不会空。
3. **回填**（可重复、可断点）：

   ```sh
   DB_DSN=... go run ./cmd/backfill-vod-source -dry-run
   DB_DSN=... go run ./cmd/backfill-vod-source -phase=source
   DB_DSN=... go run ./cmd/backfill-vod-source -phase=lines
   DB_DSN=... go run ./cmd/backfill-vod-source -phase=sparse
   ```

   - `-dry-run` 先看：待补绑定、待造线路、待纠正主源 priority、待标 legacy_sparse。
   - `lines` 断点存 `backfill_state`，进程被杀后直接重跑；`-reset` 才从头。
   - `source` 会把 canonical 绑定纠正为 `priority=0`（早期自愈可能写了 100）。
   - **顺序必须是 source → lines → sparse → 合并**。先合并会让新挂的绑定在
     `vod_source` 里缺失（sources_count=0），线路字典也没造好，之后很难补。
4. **核对**：`vod_source` 覆盖所有有源键的 vod；`vod_line` 覆盖有剧集的 vod；
   `legacy_sparse` 只增不减。
5. **打开后台合并入口**：预检 → apply → 拆分。

## 2. 合并操作口径

- apply 前必须：采集队列**已暂停**、Redis 在途注册为空、DB 无 `running` 采集任务
  （闸门三次检查；任一读失败都拒绝执行）。
- 先调 `POST collect/merge/preflight` 拿 `fingerprint`，再调
  `POST collect/merge`（body 带 `request_id`，网络重试用同一个）。
- 指纹不一致返回 `state_changed`，重新预检；`blockers` 非空会以 409 拒绝。
  `conflicts` 只是会被去重/覆盖的行数提示，不阻止执行。
- 拆分只还原结构 + 归档的冲突行；存活行留目标，播放日累计不拆。

## 2.1 legacy_sparse 重排（合并前置）

`POST collect/renumber {"vod_id":1}`：把该作品 sid 压成 0..n-1，同事务改
`vod_line.sid`、`vod_episode.source_index`、`play_log.source_index`、`danmaku.vod_sid`，
成功后清 `legacy_sparse` 并抬 `updated_at`。与合并共用队列闸门与命名锁；
已经稠密/无标记返回 409，无线路 400。实现上先把整部片搬到临时 `vod_id=0`
（队列已暂停 + 全局锁，同一时刻只有一个重排在跑），避开 `uk_ep` 冲突。

## 3. 采集心跳丢失的恢复

- worker 连续 2 次心跳失败会取消当前 handle：剧集/线路写入在事务内回滚，
  `collect_job` 落 `failed`，全文是「采集心跳丢失，已中止；断点已保留，可在采集页断点续采」。
- 它**不会**自动回队（避免同一任务在两个 worker 并行）。
- 恢复步骤：采集页确认任务状态为 failed → 点「断点续采」；或在后台清掉/中断该任务。
- 合并闸门的 DB 检查只认 `status='running'`，failed/canceled 不会阻塞合并。

## 4. 回滚

- **回滚旧代码前先暂停采集**：后台暂停队列 → 等在途任务为 0 → 再切代码。
  旧代码写 `vod_episode` 不会维护 `vod_line`，切回新代码后读路径会按旧线路映射出列表；
  回滚期间产生的剧集需要重跑 `backfill-vod-source`（source → lines → sparse）并核对，
  否则新线路字典与剧集不一致。
- **还没执行过合并**：代码回滚即可；迁移是前向的，库结构与新列留着不影响旧代码。
  确需删结构：
  `DROP TABLE vod_merge_ref, vod_merge_candidate, vod_merge_log, vod_line, vod_source;`
  `ALTER TABLE vod DROP INDEX idx_vod_name_norm, DROP COLUMN name_norm,
   DROP COLUMN merged_into, DROP COLUMN legacy_sparse, DROP INDEX idx_vod_legacy;`
- **已经合并过**：按 `vod_merge_log.created_at` **倒序**逐条拆分（后合的拆在先，
  链式合并必须先拆后一次），`split_at IS NULL` 全部拆完并确认源作品恢复后，再回滚代码/结构。
  顺序反了会被 4417（merge_chain）拦住；不要按任意顺序遍历，也不要直接删表——
  那会永久丢失 sid_map 与冲突行快照。
- `vod_play_daily` 的合并是相加、拆分不还原（方案已定）；回滚前接受这一点。
