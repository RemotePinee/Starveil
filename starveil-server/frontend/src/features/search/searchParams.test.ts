import { describe, expect, it } from 'vitest';
import { validateSearch } from './searchParams';

describe('validateSearch', () => {
  it('trims the keyword and defaults to page 1', () => {
    expect(validateSearch({ wd: '  星际  ', page: '2' })).toEqual({ wd: '星际', page: 2 });
  });

  it('rejects invalid pages and caps absurd ones', () => {
    expect(validateSearch({ wd: 'x', page: '0' })).toEqual({ wd: 'x', page: 1 });
    expect(validateSearch({ wd: 'x', page: 'abc' })).toEqual({ wd: 'x', page: 1 });
    expect(validateSearch({ wd: 'x', page: '999999' })).toEqual({ wd: 'x', page: 10_000 });
  });

  it('handles missing input', () => {
    expect(validateSearch({})).toEqual({ wd: '', page: 1 });
  });
});
