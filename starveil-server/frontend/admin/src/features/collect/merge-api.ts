/**
 * 多源同剧归并：候选/合并/拆分/审计/别名的接口封装与类型。
 *
 * 契约来源：架构 2026-11-29 在工程大队确认。
 * - 候选：GET collect/merge-candidates?kind=cross|same
 * - 合并：POST collect/merge（target_vod_id + merge_vod_ids[] + request_id + dry_run）
 *   dry_run=true 返回 preflight token；apply 时若状态变化，后端回 4419 state_changed。
 * - 拆分：POST collect/merge/split（merge_id）
 * - 审计：GET collect/merge-audits
 * - 别名：GET collect/aliases?primary_vod_id=
 *
 * 错误码（int，看 ApiEnvelope.code 不看 HTTP status）：
 * - 4414 queue_running：采集队列有任务，禁止合并/拆分。
 * - 4415 merge_locked：目标 vod 已被另一次合并锁定。
 * - 4416 legacy_sparse：历史稀疏数据，需要人工补全。
 * - 4417 merge_chain：检测到合并链，禁止再并。
 * - 4418 sid_limit_exceeded：合并后线路数超过上限。
 * - 4419 state_changed：dry_run 与 apply 之间数据被改动。
 */
import { api, ApiError } from '@/lib/api';

export const MergeErrorCode = {
  QUEUE_RUNNING: 4414,
  MERGE_LOCKED: 4415,
  LEGACY_SPARSE: 4416,
  MERGE_CHAIN: 4417,
  SID_LIMIT: 4418,
  STATE_CHANGED: 4419,
} as const;

/** 把 44xx 错误翻成操作向文案；其它错误透传后端 msg。 */
export function mergeErrorText(error: unknown): string {
  if (!(error instanceof ApiError)) return '操作失败，请稍后重试';
  switch (error.code) {
    case MergeErrorCode.QUEUE_RUNNING:
      return '采集队列正在跑，等当前任务结束再合并';
    case MergeErrorCode.MERGE_LOCKED:
      return '目标影片正被另一次合并占用，请稍后再试';
    case MergeErrorCode.LEGACY_SPARSE:
      return '这条是历史稀疏数据，需要先在片库补齐字段再合并';
    case MergeErrorCode.MERGE_CHAIN:
      return '检测到合并链，请先拆开已有的合并再操作';
    case MergeErrorCode.SID_LIMIT:
      return '合并后线路数超过上限，请先精简部分线路';
    case MergeErrorCode.STATE_CHANGED:
      return '预览之后数据被改动，请重新生成预览';
    default:
      return error.message || '操作失败，请稍后重试';
  }
}

/* ---------- 类型 ---------- */

export type MergeCandidate = {
  /** 候选组 id（前端表格主键） */
  group_id: string;
  vod_name: string;
  vod_year?: string;
  /** 组内 vod 数 */
  vod_count: number;
  /** 跨源/同源的活跃来源数（DISTINCT source_site_id） */
  sources_count: number;
  /** 组内 vod 列表（确认合并时选主 vod 用） */
  vods: Array<{
    vod_id: number;
    vod_name: string;
    source_site: string;
    episodes: number;
    favorites: number;
    play_records: number;
  }>;
  /** 用户数据冲突计数：收藏/观看进度指向同一 vod_name 不同 vod_id 的去重数 */
  conflict_users: number;
};

export type AliasRow = {
  alias_vod_id: number;
  alias_name: string;
  primary_vod_id: number;
  primary_name: string;
  /** auto=采集自动判重；manual=运营手动指定 */
  kind: 'auto' | 'manual';
  created_at: string;
};

export type MergeAudit = {
  merge_id: string;
  target_vod_id: number;
  target_name: string;
  merged_vod_ids: number[];
  operator: string;
  request_id: string;
  created_at: string;
  undone_at?: string;
};

export type MergePreflight = {
  /** apply 时必须回带的 token，后端据此判断 4419 */
  preflight_token: string;
  /** 合并后的总线路数（前端用来预估是否触顶 4418） */
  total_lines: number;
  /** 会被合并走的 vod_id 列表（与请求 merge_vod_ids 一致） */
  merge_vod_ids: number[];
};

/* ---------- 查询键 ---------- */

export const mergeKeys = {
  all: ['collect', 'merge'] as const,
  candidates: (kind: 'cross' | 'same') => [...mergeKeys.all, 'candidates', kind] as const,
  audits: () => [...mergeKeys.all, 'audits'] as const,
  aliases: (primaryVodId: number) => [...mergeKeys.all, 'aliases', primaryVodId] as const,
};

/* ---------- API ---------- */

export function fetchMergeCandidates(kind: 'cross' | 'same') {
  return api.get<{ list: MergeCandidate[] }>(`collect/merge-candidates?kind=${kind}`);
}

export function fetchMergeAudits() {
  return api.get<{ list: MergeAudit[] }>('collect/merge-audits');
}

export function fetchAliases(primaryVodId: number) {
  return api.get<{ list: AliasRow[] }>(`collect/aliases?primary_vod_id=${primaryVodId}`);
}

/** dry_run=true 拿 preflight token；dry_run=false 真正的合并，必须带 token。 */
export function postMerge(input: {
  target_vod_id: number;
  merge_vod_ids: number[];
  request_id: string;
  dry_run: boolean;
  preflight_token?: string;
}) {
  return api.post<MergePreflight | { merged: number }>('collect/merge', input);
}

export function postMergeSplit(mergeId: string) {
  return api.post<{ undone: boolean }>('collect/merge/split', { merge_id: mergeId });
}
