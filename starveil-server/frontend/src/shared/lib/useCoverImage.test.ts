import { describe, expect, it } from 'vitest';
import { IMG_FADE_CLASS } from './useCoverImage';

describe('IMG_FADE_CLASS', () => {
  it('exposes the shared poster fade class name', () => {
    expect(IMG_FADE_CLASS).toBe('sf-img-fade');
  });
});
