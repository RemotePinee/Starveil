import { describe, expect, it } from 'vitest';
import { validateCatalogSearch, withoutType } from './searchParams';

describe('validateCatalogSearch', () => {
  it('keeps known values and drops invalid sorts', () => {
    expect(validateCatalogSearch({ type: '3', by: 'score', area: ' 日本 ', page: '2' })).toEqual({
      type: 3,
      by: 'score',
      area: '日本',
      year: undefined,
      class: undefined,
      lang: undefined,
      page: 2,
    });
    expect(validateCatalogSearch({ by: 'hits desc' }).by).toBeUndefined();
  });

  it('rejects non-positive types and pages', () => {
    expect(validateCatalogSearch({ type: '0', page: '0' })).toMatchObject({
      type: undefined,
      page: undefined,
    });
  });

  it('removes the type key from route search', () => {
    expect(withoutType({ type: 2, by: 'hits' })).toEqual({ by: 'hits' });
  });
});
