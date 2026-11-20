import { describe, expect, it } from 'vitest';
import { payPageUrl, splitCardCode } from './card';

describe('splitCardCode', () => {
  it('keeps a single code intact and uppercases it', () => {
    expect(splitCardCode(' ab12cd34ef56gh78 ')).toEqual({ cardNo: 'AB12CD34EF56GH78', cardPwd: '' });
  });

  it('splits legacy two-part cards on dash, colon or whitespace', () => {
    expect(splitCardCode('abc-123')).toEqual({ cardNo: 'ABC', cardPwd: '123' });
    expect(splitCardCode('abc:123')).toEqual({ cardNo: 'ABC', cardPwd: '123' });
    expect(splitCardCode('abc 123')).toEqual({ cardNo: 'ABC', cardPwd: '123' });
  });

  it('does not guess when there are more than two parts', () => {
    expect(splitCardCode('a b c')).toEqual({ cardNo: 'A B C', cardPwd: '' });
  });
});

describe('payPageUrl', () => {
  it('encodes channel and order code without letting them rewrite the query', () => {
    const url = payPageUrl('alipay&amount=0.01', 'SF 1');
    expect(url.startsWith('/api/v1.user/pay?')).toBe(true);
    const query = new URLSearchParams(url.split('?')[1]);
    expect(query.get('payment')).toBe('alipay&amount=0.01');
    expect(query.get('order_code')).toBe('SF 1');
  });
});
