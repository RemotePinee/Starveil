const STORAGE_KEY = 'starveil.web.watch-progress.v1';
const MAX_ENTRIES = 60;
const TTL_MS = 7 * 24 * 60 * 60 * 1000;
const MIN_RESUME_SEC = 3;

export type LocalProgressEntry = {
  sec: number;
  updatedAt: number;
};

type ProgressMap = Record<string, LocalProgressEntry>;

function entryKey(vodId: number, nid: number): string {
  return `${vodId}:${nid}`;
}

function readMap(): ProgressMap {
  if (typeof window === 'undefined') return {};
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY);
    if (!raw) return {};
    const parsed = JSON.parse(raw) as unknown;
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) return {};
    return parsed as ProgressMap;
  } catch {
    return {};
  }
}

function writeMap(map: ProgressMap): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(map));
  } catch {
    // 隐私模式或配额不足时静默降级，不影响播放。
  }
}

/** 读取单集本地断点（游客与已登录共用，防止浏览器后台回收/刷新标签页后回到 00:00）。 */
export function readLocalProgress(vodId: number, nid: number, now = Date.now()): LocalProgressEntry | null {
  if (vodId <= 0 || nid <= 0) return null;
  const entry = readMap()[entryKey(vodId, nid)];
  if (!entry || !Number.isFinite(entry.sec) || !Number.isFinite(entry.updatedAt)) return null;
  if (entry.sec < MIN_RESUME_SEC || now - entry.updatedAt > TTL_MS) return null;
  return { sec: Math.floor(entry.sec), updatedAt: entry.updatedAt };
}

/** 保存单集本地断点并按最近更新做 60 条 LRU 裁剪。 */
export function writeLocalProgress(vodId: number, nid: number, seconds: number, now = Date.now()): void {
  if (vodId <= 0 || nid <= 0 || !Number.isFinite(seconds) || seconds < MIN_RESUME_SEC) return;
  const map = readMap();
  map[entryKey(vodId, nid)] = { sec: Math.floor(seconds), updatedAt: now };

  const entries = Object.entries(map).filter(
    ([, item]) => item && Number.isFinite(item.sec) && Number.isFinite(item.updatedAt) && now - item.updatedAt <= TTL_MS,
  );
  if (entries.length > MAX_ENTRIES) {
    entries.sort((a, b) => b[1].updatedAt - a[1].updatedAt);
    entries.length = MAX_ENTRIES;
  }
  writeMap(Object.fromEntries(entries));
}

/** 播完自然结束时清除本地断点，下次重看从片头开始。 */
export function clearLocalProgress(vodId: number, nid: number): void {
  if (vodId <= 0 || nid <= 0) return;
  const map = readMap();
  const key = entryKey(vodId, nid);
  if (!(key in map)) return;
  delete map[key];
  writeMap(map);
}

/** 合并服务端断点与本地断点：谁更新更近优先谁，保证切标签/刷新/跨端续播都不回跳片头。 */
export function resolveResumeSeconds(
  server: { sec: number; updatedAtSec?: number } | null,
  local: LocalProgressEntry | null,
): number {
  const serverSec = server && Number.isFinite(server.sec) && server.sec >= MIN_RESUME_SEC ? Math.floor(server.sec) : 0;
  const localSec = local && Number.isFinite(local.sec) && local.sec >= MIN_RESUME_SEC ? Math.floor(local.sec) : 0;
  if (serverSec <= 0) return localSec;
  if (localSec <= 0) return serverSec;
  const serverMs = server?.updatedAtSec && server.updatedAtSec > 0 ? server.updatedAtSec * 1000 : 0;
  if (serverMs <= 0) return Math.max(serverSec, localSec);
  return local!.updatedAt >= serverMs ? localSec : serverSec;
}
