import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  clearLocalProgress,
  readLocalProgress,
  resolveResumeSeconds,
  writeLocalProgress,
} from './localProgress';

describe('localProgress', () => {
  const store = new Map<string, string>();
  const originalWindow = globalThis.window;

  beforeEach(() => {
    store.clear();
    Object.defineProperty(globalThis, 'window', {
      configurable: true,
      value: {
        localStorage: {
          getItem: (key: string) => store.get(key) ?? null,
          setItem: (key: string, value: string) => {
            store.set(key, value);
          },
          removeItem: (key: string) => {
            store.delete(key);
          },
        },
      },
    });
  });

  afterEach(() => {
    Object.defineProperty(globalThis, 'window', {
      configurable: true,
      value: originalWindow,
    });
  });

  it('persists, reads, ignores tiny offsets, and clears episode progress', () => {
    const now = 1_700_000_000_000;
    writeLocalProgress(212, 1, 2, now);
    expect(readLocalProgress(212, 1, now)).toBeNull();

    writeLocalProgress(212, 1, 145.8, now);
    expect(readLocalProgress(212, 1, now)).toEqual({ sec: 145, updatedAt: now });

    clearLocalProgress(212, 1);
    expect(readLocalProgress(212, 1, now)).toBeNull();
  });

  it('expires entries older than 7 days and trims LRU beyond 60 entries', () => {
    const base = 1_700_000_000_000;
    for (let i = 1; i <= 65; i++) {
      writeLocalProgress(100, i, 30 + i, base + i * 1000);
    }
    expect(readLocalProgress(100, 1, base + 70_000)).toBeNull();
    expect(readLocalProgress(100, 65, base + 70_000)?.sec).toBe(95);

    const eightDaysLater = base + 8 * 24 * 60 * 60 * 1000;
    expect(readLocalProgress(100, 65, eightDaysLater)).toBeNull();
  });

  it('prefers the fresher timestamp between server and local progress', () => {
    expect(resolveResumeSeconds(null, { sec: 88, updatedAt: 2000 })).toBe(88);
    expect(resolveResumeSeconds({ sec: 120, updatedAtSec: 10 }, null)).toBe(120);
    expect(resolveResumeSeconds({ sec: 120, updatedAtSec: 100 }, { sec: 240, updatedAt: 150_000 })).toBe(240);
    expect(resolveResumeSeconds({ sec: 300, updatedAtSec: 200 }, { sec: 240, updatedAt: 150_000 })).toBe(300);
    expect(resolveResumeSeconds({ sec: 120, updatedAtSec: 0 }, { sec: 240, updatedAt: 150_000 })).toBe(240);
  });
});
