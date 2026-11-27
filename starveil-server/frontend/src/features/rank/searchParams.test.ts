import { describe, expect, it } from 'vitest';
import { validateRankSearch } from './searchParams';

describe('validateRankSearch', () => {
  it('defaults unknown or legacy zhui tab to list', () => {
    expect(validateRankSearch({})).toEqual({ tab: 'list' });
    expect(validateRankSearch({ tab: 'zhui' })).toEqual({ tab: 'list' });
  });

  it('accepts week and day rank tabs', () => {
    expect(validateRankSearch({ tab: 'week' })).toEqual({ tab: 'week' });
    expect(validateRankSearch({ tab: 'day' })).toEqual({ tab: 'day' });
  });
});
