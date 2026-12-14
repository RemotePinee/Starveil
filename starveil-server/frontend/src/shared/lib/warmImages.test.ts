import { afterEach, describe, expect, it, vi } from 'vitest';
import { clearWarmedImagesForTest, warmImages } from './warmImages';

describe('warmImages', () => {
  const OriginalImage = globalThis.Image;

  afterEach(() => {
    clearWarmedImagesForTest();
    globalThis.Image = OriginalImage;
    vi.restoreAllMocks();
  });

  it('deduplicates urls, skips empty values, and respects limit', () => {
    const created: Array<{ src: string; decoding: string; decoded: boolean }> = [];
    class FakeImage {
      src = '';
      decoding = '';
      decoded = false;
      constructor() {
        created.push(this);
      }
      decode() {
        this.decoded = true;
        return Promise.resolve();
      }
    }
    globalThis.Image = FakeImage as unknown as typeof Image;

    warmImages(['', '  ', null, undefined, 'https://img/a.jpg', 'https://img/a.jpg', 'https://img/b.jpg', 'https://img/c.jpg'], 2);

    expect(created.map((item) => item.src)).toEqual(['https://img/a.jpg', 'https://img/b.jpg']);
    expect(created.every((item) => item.decoding === 'async' && item.decoded)).toBe(true);

    // Second call skips already warmed URLs and warms only the remaining one.
    warmImages(['https://img/a.jpg', 'https://img/c.jpg'], 2);
    expect(created.map((item) => item.src)).toEqual(['https://img/a.jpg', 'https://img/b.jpg', 'https://img/c.jpg']);
  });
});
