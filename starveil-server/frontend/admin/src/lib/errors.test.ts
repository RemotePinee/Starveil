import { describe, expect, it } from 'vitest';
import { ApiError, AuthError } from '@/lib/api';
import { errorText } from '@/lib/errors';

describe('errorText 错误映射', () => {
  it('Go 包装串换成人话，原文只进 console', () => {
    const wrapped = new ApiError(400, 'service: 更新影片失败: mysql: 更新影片失败: sql: connection refused');
    expect(errorText(wrapped)).toBe('操作失败，请重试');
  });

  it('后端写给人看的校验文案原样透出', () => {
    expect(errorText(new ApiError(400, '订单已处理，未改动'))).toBe('订单已处理，未改动');
  });

  it('按契约错误码映射', () => {
    expect(errorText(new ApiError(429, 'x'))).toBe('操作过于频繁，请稍后重试');
    expect(errorText(new ApiError(403, 'x'))).toBe('没有权限执行该操作');
    expect(errorText(new AuthError(), '保存失败')).toBe('登录已失效，请重新登录');
  });

  it('未知异常只给兜底文案，不把 message 抛给运营', () => {
    expect(errorText(new Error('Cannot read properties of undefined'), '保存失败，请重试')).toBe(
      '保存失败，请重试',
    );
  });
});
