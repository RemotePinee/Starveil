import { describe, expect, it } from 'vitest';
import type { AdSlot } from '@/shared/api/types';
import { activeAd, adInterval, shouldInsertFeed } from './ad';

function slot(patch: Partial<AdSlot> = {}): AdSlot {
  return {
    status: 1,
    description: 'slot_1',
    image: '',
    url: '',
    title: '推荐',
    subtitle: '',
    seconds: 0,
    interval: 0,
    ...patch,
  };
}

describe('web ad slots', () => {
  it('requires the master switch and real material', () => {
    expect(activeAd(slot())).not.toBeNull();
    expect(activeAd(slot({ status: 0 }))).toBeNull();
    expect(activeAd(slot({ title: '', subtitle: '', image: '' }))).toBeNull();
  });

  it('keeps interval bounded and only inserts at the configured cadence', () => {
    expect(adInterval(slot({ interval: 0 }))).toBe(0);
    expect(adInterval(slot({ interval: 99 }))).toBe(20);
    expect(shouldInsertFeed(0, 0)).toBe(false);
    expect(shouldInsertFeed(2, 3)).toBe(true);
    expect(shouldInsertFeed(3, 3)).toBe(false);
  });
});
