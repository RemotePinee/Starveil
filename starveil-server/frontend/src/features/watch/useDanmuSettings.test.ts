import { describe, expect, it } from 'vitest';
import { DEFAULT_DANMU_CONFIG } from './DanmuControls';
import { parseStoredDanmu } from './useDanmuSettings';

describe('parseStoredDanmu', () => {
  it('falls back to defaults on null or invalid JSON', () => {
    expect(parseStoredDanmu(null)).toEqual({ enabled: true, config: DEFAULT_DANMU_CONFIG });
    expect(parseStoredDanmu('{bad')).toEqual({ enabled: true, config: DEFAULT_DANMU_CONFIG });
  });

  it('clamps numeric bounds and filters malformed blocked keywords', () => {
    const parsed = parseStoredDanmu(
      JSON.stringify({
        enabled: false,
        config: {
          opacity: 5,
          speed: -20,
          areaStart: 90,
          areaEnd: 10,
          maskTop: false,
          maskScroll: true,
          maskBottom: false,
          blocked: ['剧透', '', 123],
        },
      }),
    );
    expect(parsed.enabled).toBe(false);
    expect(parsed.config.opacity).toBe(1);
    expect(parsed.config.speed).toBe(0);
    expect(parsed.config.areaStart).toBe(80);
    expect(parsed.config.areaEnd).toBe(90);
    expect(parsed.config.blocked).toEqual(['剧透']);
  });
});
