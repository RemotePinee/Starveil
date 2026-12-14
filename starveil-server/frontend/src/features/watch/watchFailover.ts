import type { PlayLine, PlaySource, PlayURL } from '@/shared/api/types';

/**
 * 从同集多源清单中挑选下一条可用且未试过的线路。
 * `triedSids` 由页面按 (vodId, nid) 维护，保证坏源不会来回 ping-pong。
 */
export function pickNextPlayableLine(
  lines: readonly PlayLine[] | undefined,
  currentSid: number,
  triedSids: ReadonlySet<number>,
): PlayLine | null {
  if (!lines || lines.length === 0) return null;
  for (const line of lines) {
    if (line.status !== 'ready') continue;
    if (line.sid === currentSid || triedSids.has(line.sid)) continue;
    if (!line.url) continue;
    return line;
  }
  return null;
}

/** 查找当前线路中的下一集（用于播完自动连播）。 */
export function findNextEpisode(source: PlaySource | undefined, currentNid: number): PlayURL | null {
  if (!source || source.urls.length === 0) return null;
  const idx = source.urls.findIndex((item) => item.nid === currentNid);
  if (idx < 0 || idx + 1 >= source.urls.length) return null;
  return source.urls[idx + 1] ?? null;
}

/**
 * 切换线路时解析目标集号：
 * 优先保留同集号 `currentNid`；若目标线路总集数更少不含该集，回落到最末一集，避免跳空地址。
 */
export function resolveEpisodeForSource(target: PlaySource, currentNid: number): number {
  if (target.urls.some((item) => item.nid === currentNid)) return currentNid;
  return target.urls[target.urls.length - 1]?.nid ?? target.urls[0]?.nid ?? currentNid;
}
