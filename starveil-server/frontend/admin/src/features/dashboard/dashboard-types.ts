/**
 * 概览页与采集流水线共用的数据类型。
 *
 * 单独成文件是因为 CollectPipeline 要引用这两个类型，而它们原本定义在
 * DashboardPage 内部——组件反向 import 页面会把页面也拖进依赖图，
 * 拆出来更干净。
 */

/** `/admin/api/collect/status`：队列三段计数，未配置 Redis 时 enabled=false。 */
export type QueueStatus = {
  enabled: boolean;
  paused?: boolean;
  queued: number;
  dead: number;
  current?: { id: string; source_id: number; pages: number; started_at: string } | null;
  /**
   * 最近一次完成任务的快照（server 侧 starveil:collect:last）。
   * at 是那次完成的时间，卡片上要跟数字一起显示——只说「最近 +80」
   * 而不说什么时候，运营没法判断这个数是不是刚采的。
   */
  last?: { imported?: number; at?: string };
};

/**
 * `/admin/api/collect/jobs` 的单条任务。
 *
 * status 是 collect_job 表的 ENUM：queued / running / done / failed。
 * imported 是本次成功入库的影片数，failed 时通常为 0。
 */
export type CollectJob = {
  id: number;
  source_id: number;
  source_url: string;
  pages: number;
  imported: number;
  attempts: number;
  status: string;
  error: string;
  started_at: string;
  finished_at: string;
};
