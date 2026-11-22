import { describe, expect, it } from 'vitest';
import { validateLoginSearch } from './searchParams';

describe('validateLoginSearch', () => {
  it('keeps same-origin absolute paths', () => {
    expect(validateLoginSearch({ redirect: '/me' })).toEqual({ redirect: '/me' });
    expect(validateLoginSearch({ redirect: '/filter?type=1' })).toEqual({ redirect: '/filter?type=1' });
  });

  it('drops protocol-relative and external targets', () => {
    expect(validateLoginSearch({ redirect: '//evil.example' })).toEqual({});
    expect(validateLoginSearch({ redirect: '/\\evil.example' })).toEqual({});
    expect(validateLoginSearch({ redirect: '/\t/evil.example' })).toEqual({});
    expect(validateLoginSearch({ redirect: 'https://evil.example' })).toEqual({});
    expect(validateLoginSearch({ redirect: 'javascript:alert(1)' })).toEqual({});
  });

  it('handles missing or oversized input', () => {
    expect(validateLoginSearch({})).toEqual({});
    expect(validateLoginSearch({ redirect: `/${'a'.repeat(400)}` })).toEqual({});
  });
});
