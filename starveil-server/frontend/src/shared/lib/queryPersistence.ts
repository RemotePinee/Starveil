import type { QueryClient, QueryKey } from '@tanstack/react-query';

/**
 * 会话页首帧快照：把公开内容与已登录账户页的 Query 数据写进 sessionStorage。
 *
 * 工程保护：
 * 1. 仅监听 `updated` + `action.type === 'success'` 事件，不在 observer 增删/fetching 期间重复序列化；
 * 2. 对高基数前缀（如 `vod`）按 `dataUpdatedAt` 保留最近条目，并限制总体积上限（1.5 MB），
 *    避免长会话浏览几十部影片后撑爆 sessionStorage 配额或阻塞主线程；
 * 3. 登出时由 `clearQueryPersistence()` 清空，不同账号绝不串数据。
 */
const STORAGE_KEY = 'starveil.web.' + 'query-cache.v1';
const MAX_VOD_ENTRIES = 10;
const MAX_TOTAL_ENTRIES = 40;
const MAX_PAYLOAD_CHARS = 1_500_000;
const FLUSH_DELAY_MS = 250;

const SNAPSHOT_PREFIXES: Record<string, true> = {
  config: true,
  home: true,
  vod: true,
  topics: true,
  live: true,
  session: true,
  account: true,
  messages: true,
  points: true,
  member: true,
  withdraw: true,
  gbook: true,
};

export type Snapshot = {
  key: QueryKey;
  data: unknown;
};

export type SnapshotCandidate = {
  key: QueryKey;
  data: unknown;
  updatedAt: number;
};

function isPersistableKey(key: QueryKey): boolean {
  return typeof key[0] === 'string' && SNAPSHOT_PREFIXES[key[0]] === true;
}

/** 筛选、限额并按最近更新排序生成待落盘快照，避免高基数查询挤占首页与配置缓存。 */
export function selectSnapshotEntries(
  candidates: readonly SnapshotCandidate[],
  options: { maxVod?: number; maxTotal?: number; maxChars?: number } = {},
): Snapshot[] {
  const maxVod = options.maxVod ?? MAX_VOD_ENTRIES;
  const maxTotal = options.maxTotal ?? MAX_TOTAL_ENTRIES;
  const maxChars = options.maxChars ?? MAX_PAYLOAD_CHARS;

  const priority: SnapshotCandidate[] = [];
  const vodList: SnapshotCandidate[] = [];

  for (const item of candidates) {
    if (!isPersistableKey(item.key) || item.data === undefined) continue;
    if (item.key[0] === 'vod') vodList.push(item);
    else priority.push(item);
  }

  vodList.sort((a, b) => b.updatedAt - a.updatedAt);
  priority.sort((a, b) => b.updatedAt - a.updatedAt);

  const merged = [...priority, ...vodList.slice(0, maxVod)].slice(0, maxTotal);
  const out: Snapshot[] = [];
  let chars = 2;
  for (const item of merged) {
    const entry: Snapshot = { key: item.key, data: item.data };
    let serialized: string;
    try {
      serialized = JSON.stringify(entry);
    } catch {
      continue;
    }
    if (chars + serialized.length + 1 > maxChars) continue;
    chars += serialized.length + 1;
    out.push(entry);
  }
  return out;
}

/** 登出或会话失效时清掉整份快照；公开内容下一次进入再重新写。 */
export function clearQueryPersistence(): void {
  if (typeof window === 'undefined') return;
  try {
    window.sessionStorage.removeItem(STORAGE_KEY);
  } catch {
    // 隐私模式下 sessionStorage 可能不可写；清不掉也不影响内存会话。
  }
}

/** 应用启动、创建 QueryClient 后同步恢复；失败只当没有快照。 */
export function hydrateQueryCache(client: QueryClient): void {
  if (typeof window === 'undefined') return;
  try {
    const raw = window.sessionStorage.getItem(STORAGE_KEY);
    if (!raw) return;
    const entries = JSON.parse(raw) as Snapshot[];
    if (!Array.isArray(entries)) return;
    for (const entry of entries) {
      if (!Array.isArray(entry.key) || !isPersistableKey(entry.key)) continue;
      client.setQueryData(entry.key, entry.data, { updatedAt: 0 });
    }
  } catch {
    // 隐私模式/配额不足/旧格式：首帧退回网络请求，不影响页面。
  }
}

/** 订阅 QueryCache，仅在成功响应后低频空闲落盘。 */
export function installQueryPersistence(client: QueryClient): void {
  if (typeof window === 'undefined') return;
  let timer = 0;

  const flush = () => {
    timer = 0;
    try {
      const candidates: SnapshotCandidate[] = client.getQueryCache().getAll().map((query) => ({
        key: query.queryKey,
        data: query.state.data,
        updatedAt: query.state.dataUpdatedAt,
      }));
      const entries = selectSnapshotEntries(candidates);
      if (entries.length === 0) return;
      window.sessionStorage.setItem(STORAGE_KEY, JSON.stringify(entries));
    } catch {
      // 快照不是业务数据：写失败时保留内存中的数据即可。
    }
  };

  const schedule = () => {
    if (timer) return;
    timer = window.setTimeout(() => {
      if (typeof window.requestIdleCallback === 'function') {
        window.requestIdleCallback(flush, { timeout: 600 });
      } else {
        flush();
      }
    }, FLUSH_DELAY_MS);
  };

  client.getQueryCache().subscribe((event) => {
    if (event.type !== 'updated') return;
    if (event.action.type !== 'success') return;
    if (!isPersistableKey(event.query.queryKey)) return;
    schedule();
  });
}
