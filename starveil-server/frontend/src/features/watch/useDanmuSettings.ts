import { useCallback, useState } from 'react';
import { DEFAULT_DANMU_CONFIG, type DanmuConfig } from './DanmuControls';

const STORAGE_KEY = 'starveil.web.danmu.v1';

export type StoredDanmuState = {
  enabled: boolean;
  config: DanmuConfig;
};

function clamp(value: unknown, min: number, max: number, fallback: number): number {
  const num = Number(value);
  if (!Number.isFinite(num)) return fallback;
  return Math.min(max, Math.max(min, num));
}

/** 反序列化并校验本地弹幕偏好；脏数据安全回落默认值。 */
export function parseStoredDanmu(raw: string | null): StoredDanmuState {
  if (!raw) return { enabled: true, config: DEFAULT_DANMU_CONFIG };
  try {
    const parsed = JSON.parse(raw) as Partial<StoredDanmuState>;
    const cfg = (parsed.config ?? {}) as Partial<DanmuConfig>;
    const areaStart = clamp(cfg.areaStart, 0, 80, DEFAULT_DANMU_CONFIG.areaStart);
    const areaEnd = clamp(cfg.areaEnd, Math.max(areaStart + 10, 20), 100, DEFAULT_DANMU_CONFIG.areaEnd);
    const blocked = Array.isArray(cfg.blocked)
      ? cfg.blocked.filter((item): item is string => typeof item === 'string' && item.trim().length > 0).slice(0, 50)
      : DEFAULT_DANMU_CONFIG.blocked;
    return {
      enabled: typeof parsed.enabled === 'boolean' ? parsed.enabled : true,
      config: {
        opacity: clamp(cfg.opacity, 0.1, 1, DEFAULT_DANMU_CONFIG.opacity),
        speed: clamp(cfg.speed, 0, 100, DEFAULT_DANMU_CONFIG.speed),
        areaStart,
        areaEnd,
        maskTop: typeof cfg.maskTop === 'boolean' ? cfg.maskTop : DEFAULT_DANMU_CONFIG.maskTop,
        maskScroll: typeof cfg.maskScroll === 'boolean' ? cfg.maskScroll : DEFAULT_DANMU_CONFIG.maskScroll,
        maskBottom: typeof cfg.maskBottom === 'boolean' ? cfg.maskBottom : DEFAULT_DANMU_CONFIG.maskBottom,
        blocked,
      },
    };
  } catch {
    return { enabled: true, config: DEFAULT_DANMU_CONFIG };
  }
}

function readStored(): StoredDanmuState {
  if (typeof window === 'undefined') return { enabled: true, config: DEFAULT_DANMU_CONFIG };
  try {
    return parseStoredDanmu(window.localStorage.getItem(STORAGE_KEY));
  } catch {
    return { enabled: true, config: DEFAULT_DANMU_CONFIG };
  }
}

function writeStored(state: StoredDanmuState): void {
  if (typeof window === 'undefined') return;
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
  } catch {
    // 隐私模式或配额受限时静默退回内存态。
  }
}

/** 持久化弹幕开关与样式配置，切集/刷新保留用户偏好。 */
export function useDanmuSettings() {
  const [state, setState] = useState<StoredDanmuState>(readStored);

  const toggleEnabled = useCallback(() => {
    setState((prev) => {
      const next = { ...prev, enabled: !prev.enabled };
      writeStored(next);
      return next;
    });
  }, []);

  const updateConfig = useCallback((patch: Partial<DanmuConfig>) => {
    let nextConfig = DEFAULT_DANMU_CONFIG;
    setState((prev) => {
      nextConfig = { ...prev.config, ...patch };
      const next = { ...prev, config: nextConfig };
      writeStored(next);
      return next;
    });
    return nextConfig;
  }, []);

  const resetConfig = useCallback(() => {
    setState((prev) => {
      const next = { ...prev, config: DEFAULT_DANMU_CONFIG };
      writeStored(next);
      return next;
    });
  }, []);

  return {
    danmuOn: state.enabled,
    danmuConfig: state.config,
    toggleEnabled,
    updateConfig,
    resetConfig,
  };
}
