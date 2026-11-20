import { describe, expect, it } from 'vitest';
import { ApiError } from '@/lib/api';
import {
  RECONCILE_KIND_OPTIONS,
  orderStatusText,
  reconcileKindAction,
  reconcileKindHint,
  reconcileKindText,
  reconcileRunErrorText,
  yesterday,
} from './reconcile-utils';

describe('差异类型词表', () => {
  it('三种类型都有中文说法，与筛选项一致', () => {
    expect(reconcileKindText('missing_paid')).toBe('平台已支付本地未记');
    expect(reconcileKindText('platform_unpaid')).toBe('本地已发权益平台未付');
    expect(reconcileKindText('amount_mismatch')).toBe('金额不一致');
  });

  it('筛选项 = 全部 + 三种类型，值与后端一致', () => {
    expect(RECONCILE_KIND_OPTIONS.map((o) => o.value)).toEqual([
      '',
      'missing_paid',
      'platform_unpaid',
      'amount_mismatch',
    ]);
  });

  it('未知类型原样显示（不猜），空值给破折号', () => {
    expect(reconcileKindText('')).toBe('—');
    expect(reconcileKindText('timeout')).toBe('timeout');
  });
});

describe('差异处置口径', () => {
  it('三类差异各有一句「下一步做什么」', () => {
    expect(reconcileKindAction('missing_paid')).toContain('人工补单');
    expect(reconcileKindAction('platform_unpaid')).toContain('收回权益');
    expect(reconcileKindAction('amount_mismatch')).toContain('勿自动补发');
  });

  it('完整口径比表格短句更明确，尤其金额不符时要禁止自动补发', () => {
    expect(reconcileKindHint('missing_paid')).toBe('先查支付平台，确认真实到账后人工补单');
    expect(reconcileKindHint('platform_unpaid')).toBe('核对后决定是否退款或收回权益');
    expect(reconcileKindHint('amount_mismatch')).toBe('金额不符，不要自动补发');
  });

  it('未知类型给保守提示，不给出危险的自动处理暗示', () => {
    expect(reconcileKindAction('timeout')).toBe('先查日志再人工处理');
    expect(reconcileKindHint('timeout')).toContain('先查服务日志');
  });
});

describe('订单/平台状态中文', () => {
  it('常见状态有中文', () => {
    expect(orderStatusText('pending')).toBe('待支付');
    expect(orderStatusText('paid')).toBe('已支付');
    expect(orderStatusText('unpaid')).toBe('未支付');
    expect(orderStatusText('closed')).toBe('已关闭');
  });

  it('认不出的平台状态原样显示，空值给破折号', () => {
    expect(orderStatusText('TRADE_SUCCESS')).toBe('TRADE_SUCCESS');
    expect(orderStatusText('')).toBe('—');
  });
});

describe('默认归属日', () => {
  it('取本地时区的昨天（不跨 UTC 漂移）', () => {
    expect(yesterday(new Date(2026, 10, 17))).toBe('2026-11-16');
    // 深夜运行也不能变成"今天"
    expect(yesterday(new Date(2026, 10, 17, 23, 40))).toBe('2026-11-16');
  });

  it('跨月与跨年都退回上一年的最后一天', () => {
    expect(yesterday(new Date(2026, 2, 1))).toBe('2026-02-28');
    expect(yesterday(new Date(2026, 0, 1))).toBe('2025-12-31');
  });
});

describe('跑对账的错误文案', () => {
  it('支付未配置要指出该去哪配，不能只说「服务端异常」', () => {
    expect(reconcileRunErrorText(new ApiError(9500, '支付未配置，无法对账'))).toBe(
      '支付未配置，无法对账：请先到「支付渠道」页配置商户参数',
    );
  });

  it('真实服务端故障仍给兜底文案', () => {
    expect(reconcileRunErrorText(new ApiError(9500, 'sql: connection refused'))).toBe(
      '服务端异常，请稍后重试',
    );
  });
});
