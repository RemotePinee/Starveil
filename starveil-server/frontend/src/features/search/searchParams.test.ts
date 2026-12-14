import { describe, expect, it } from 'vitest';
import { validateSearchParams } from './searchParams';

describe('validateSearchParams', () => {
  it('normalizes keyword and pagination boundaries', () => {
    expect(validateSearchParams({})).toEqual({});
    expect(validateSearchParams({ wd: '  沙丘  ', page: '1' })).toEqual({ wd: '沙丘' });
    expect(validateSearchParams({ wd: '沙丘', page: '3' })).toEqual({ wd: '沙丘', page: 3 });
    expect(validateSearchParams({ wd: '   ', page: -2 })).toEqual({});
  });
});
