import { describe, expect, it } from 'vitest';
import { splitNumericTokens } from './AnimatedNumber';

describe('splitNumericTokens', () => {
  it('assigns stable right-to-left positional keys across digit growth', () => {
    const nine = splitNumericTokens('9');
    const ten = splitNumericTokens('10');

    expect(nine).toEqual([{ kind: 'digit', digit: 9, key: 'd-0' }]);
    expect(ten).toEqual([
      { kind: 'digit', digit: 1, key: 'd-1' },
      { kind: 'digit', digit: 0, key: 'd-0' },
    ]);
  });

  it('preserves locale separators cleanly alongside digit reels', () => {
    const tokens = splitNumericTokens('2,677');
    expect(tokens.map((t) => (t.kind === 'digit' ? t.digit : t.char))).toEqual([2, ',', 6, 7, 7]);
    expect(tokens.filter((t) => t.kind === 'digit').map((t) => t.key)).toEqual(['d-3', 'd-2', 'd-1', 'd-0']);
  });
});
