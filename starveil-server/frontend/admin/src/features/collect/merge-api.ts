/**
 * 多源同剧归并：候选/合并/拆分/审计/别名的接口封装与类型。
 *
 * 契约来源：架构 2026-11-29 在工程大队确认，后端 974f0de / 6320861 落地。
 * - 候选：GET collect/merge-candidates?kind=cross|same&status=&page=&limit=
 * - 驳回：POST collect/merge-candidates/reject {id, reason}
 *   仅 pending 可驳回，非 pending 回 4419 state_changed；reason 必填。
 * - 预检：POST collect/merge/preflight {target_vod_id, merge_vod_ids}
 *   返回 plan + fingerprint，apply 必须带 fingerprint。
 * - 合并：POST collect/merge {target_vod_id, merge_vod_ids, fingerprint, request_id}
 * - 拆分：POST collect/merge/split {merge_id}
 * - 审计：GET collect/merge-audits
 * - 别名：GET collect/aliases?primary_vod_id=&source_id=&page=&limit=
 * - 撤销别名：POST collect/aliases/undo {source_site_id, source_vod_id, mode: promote|new_vod}
 *
 * operator 字段已从请求体移除：后端从 admin session 取当前用户落审计，
 * 前端 sessionStorage 的 username 只用于显示/预填，不作审计依据。
 *
 * 错误码（int，看 ApiEnvelope.code 不看 HTTP status）：
 * - 4414 queue_running：采集队列有任务，禁止合并/拆分。
 * - 4415 merge_locked：目标 vod 已被另一次合并锁定。
 * - 4416 legacy_sparse：历史稀疏数据，需要人工补全。
 * - 4417 merge_chain：检测到合并链，禁止再并。
 * - 4418 sid_limit_exceeded：合并后线路数超过上限。
 * - 4419 state_changed：preflight 与 apply 之间数据被改动，或候选状态非 pending。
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

export type CandidateStatus = 'pending' | 'merged' | 'rejected';

export type MergeCandidate = {
  /** 候选组 id（前端表格主键 + 驳回时回传） */
  group_id: string;
  status: CandidateStatus;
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
  source_site_id: number;
  source_vod_id: number;
  alias_vod_id: number;
  alias_name: string;
  primary_vod_id: number;
  primary_name: string;
  /** auto=采集自动判重；manual=运营手动指定 */
  kind: 'auto' | 'manual';
  created_at: string;
};

export type MergeAudit = {
  merge_id: number;
  target_vod_id: number;
  target_name: string;
  merged_vod_ids: number[];
  operator: string;
  request_id: string;
  created_at: string;
  undone_at?: string;
};

/** preflight 返回的执行计划：合并后线路、被并 vod、可能的冲突提示。 */
export type MergePlan = {
  /** apply 时必须回带的指纹：后端据此判断 4419 state_changed */
  fingerprint: string;
  /** 合并后的总线路数（前端用来预估是否触顶 4418） */
  total_lines: number;
  /** 会被合并走的 vod_id 列表（与请求 merge_vod_ids 一致） */
  merge_vod_ids: number[];
};

export type CandidatePage = {
  list: MergeCandidate[];
  total: number;
};

export type AliasPage = {
  list: AliasRow[];
  total: number;
};

/* ---------- 查询键 ---------- */

export const mergeKeys = {
  all: ['collect', 'merge'] as const,
  candidates: (kind: 'cross' | 'same', status: string, page: number) =>
    [...mergeKeys.all, 'candidates', kind, status, page] as const,
  audits: () => [...mergeKeys.all, 'audits'] as const,
  aliases: (primaryVodId: number, sourceId: number, page: number) =>
    [...mergeKeys.all, 'aliases', primaryVodId, sourceId, page] as const,
};

/* ---------- API ---------- */

export function fetchMergeCandidates(input: {
  kind: 'cross' | 'same';
  status?: CandidateStatus | '';
  page?: number;
  limit?: number;
}) {
  const qs = new URLSearchParams();
  qs.set('kind', input.kind);
  if (input.status) qs.set('status', input.status);
  if (input.page) qs.set('page', String(input.page));
  if (input.limit) qs.set('limit', String(input.limit));
  return api.get<CandidatePage>(`collect/merge-candidates?${qs.toString()}`);
}

export function rejectCandidate(input: { id: string; reason: string }) {
  return api.post<{ rejected: boolean }>('collect/merge-candidates/reject', input);
}

export function fetchMergeAudits() {
  return api.get<{ list: MergeAudit[] }>('collect/merge-audits');
}

export function fetchAliases(input: {
  primary_vod_id?: number;
  source_id?: number;
  page?: number;
  limit?: number;
}) {
  const qs = new URLSearchParams();
  if (input.primary_vod_id) qs.set('primary_vod_id', String(input.primary_vod_id));
  if (input.source_id) qs.set('source_id', String(input.source_id));
  if (input.page) qs.set('page', String(input.page));
  if (input.limit) qs.set('limit', String(input.limit));
  const suffix = qs.toString();
  return api.get<AliasPage>(`collect/aliases${suffix ? `?${suffix}` : ''}`);
}

export function undoAlias(input: {
  source_site_id: number;
  source_vod_id: number;
  mode: 'promote' | 'new_vod';
}) {
  return api.post<{ undone: boolean }>('collect/aliases/undo', input);
}

/** preflight：拿 plan + fingerprint，真正合并必须带 fingerprint。 */
export function preflightMerge(input: { target_vod_id: number; merge_vod_ids: number[] }) {
  return api.post<MergePlan>('collect/merge/preflight', input);
}

export function applyMerge(input: {
  target_vod_id: number;
  merge_vod_ids: number[];
  fingerprint: string;
  request_id: string;
}) {
  return api.post<{ merged: number }>('collect/merge', input);
}

export function postMergeSplit(input: { merge_id: number }) {
  return api.post<{ undone: boolean }>('collect/merge/split', input);
}
