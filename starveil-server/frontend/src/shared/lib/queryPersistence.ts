import type { QueryClient, QueryKey } from '@tanstack/react-query';

/**
 * 会话页首帧快照：把公开内容与已登录账户页的 Query 数据写进 sessionStorage。
 *
 * 刷新（F5）时 React Query 内存清空，但 sessionStorage 还在；先铺上一次的内容，
 * 再用 updatedAt=0 标成 stale，让 useQuery 在后台重新验证。sessionStorage 只保留
 * 当前 tab，登出时由 clearQueryPersistence() 清空，避免下一个账号在同一标签页
 * 看到上一个人的收藏、订单或消息。
 */
const STORAGE_KEY = 'starveil.web.' + 'query-cache.v1';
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

type Snapshot = {
  key: QueryKey;
  data: unknown;
};

function isPublicKey(key: QueryKey): boolean {
  return typeof key[0] === 'string' && SNAPSHOT_PREFIXES[key[0]] === true;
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
      if (!Array.isArray(entry.key) || !isPublicKey(entry.key)) continue;
      client.setQueryData(entry.key, entry.data, { updatedAt: 0 });
    }
  } catch {
    // 隐私模式/配额不足/旧格式：首帧退回网络请求，不影响页面。
  }
}

/**
 * 订阅 QueryCache，节流写入。
 *
 * sessionStorage 只保留当前 tab，关闭标签页即清；不采用 localStorage，
 * 避免把“上次搜索/上次片库”带到下次打开站点。
 */
export function installQueryPersistence(client: QueryClient): void {
  if (typeof window === 'undefined') return;
  let timer = 0;

  const flush = () => {
    timer = 0;
    try {
      const entries: Snapshot[] = [];
      for (const query of client.getQueryCache().getAll()) {
        if (!isPublicKey(query.queryKey) || query.state.data === undefined) continue;
        entries.push({ key: query.queryKey, data: query.state.data });
      }
      // 页面卸载/QueryCache 清空时不要用空数组覆盖上一份可用快照。
      if (entries.length === 0) return;
      window.sessionStorage.setItem(STORAGE_KEY, JSON.stringify(entries));
    } catch {
      // 快照不是业务数据：写失败时保留内存中的数据即可。
    }
  };

  const schedule = () => {
    if (timer) return;
    timer = window.setTimeout(flush, 80);
  };

  client.getQueryCache().subscribe(schedule);
}
