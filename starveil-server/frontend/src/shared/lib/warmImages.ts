const MAX_WARMED = 240;
const warmed = new Set<string>();

type NavigatorWithConnection = Navigator & {
  connection?: {
    saveData?: boolean;
  };
};

function isSaveDataEnabled(): boolean {
  if (typeof navigator === 'undefined') return false;
  return Boolean((navigator as NavigatorWithConnection).connection?.saveData);
}

/**
 * 静默预热首屏可见海报到浏览器图片缓存并触发后台解码：
 * 配合路由悬停预取（defaultPreload: 'intent'），让用户首次点击进入片库/榜单/短剧/专题/详情时，
 * 首屏海报已处于 complete 状态，首帧零闪烁直接立显。
 */
export function warmImages(urls: Iterable<string | null | undefined>, limit = 12): void {
  if (typeof Image === 'undefined') return;
  if (isSaveDataEnabled() || limit <= 0) return;

  let queued = 0;
  for (const raw of urls) {
    if (queued >= limit) break;
    const url = raw?.trim();
    if (!url || warmed.has(url)) continue;

    if (warmed.size >= MAX_WARMED) {
      const oldest = warmed.values().next().value;
      if (oldest) warmed.delete(oldest);
    }
    warmed.add(url);
    queued += 1;

    const img = new Image();
    img.decoding = 'async';
    img.src = url;
    if (typeof img.decode === 'function') {
      void img.decode().catch(() => undefined);
    }
  }
}

export function clearWarmedImagesForTest(): void {
  warmed.clear();
}
