import { describe, expect, it } from 'vitest';
import { ApiError } from '@/lib/api';
import {
  REFUND_STATUS_OPTIONS,
  canConfirmRefund,
  refundBadgeClass,
  refundRequestErrorText,
  refundStatusText,
  validateRefundForm,
} from './refund-utils';

describe('退款状态词表', () => {
  it('四个状态都有中文，与筛选项是同一套说法', () => {
    expect(refundStatusText('requested')).toBe('已申请');
    expect(refundStatusText('processing')).toBe('处理中');
    expect(refundStatusText('success')).toBe('成功');
    expect(refundStatusText('failed')).toBe('失败');
  });

  it('筛选项 = 全部 + 四个状态，值与后端一致', () => {
    expect(REFUND_STATUS_OPTIONS.map((o) => o.value)).toEqual([
      '',
      'requested',
      'processing',
      'success',
      'failed',
    ]);
  });

  it('未知状态原样显示（不猜），空值给破折号', () => {
    expect(refundStatusText('')).toBe('—');
    expect(refundStatusText('refunded_by_bank')).toBe('refunded_by_bank');
  });
});

describe('退款徽标与可操作状态', () => {
  it('成功绿、失败红、中间态中性', () => {
    expect(refundBadgeClass('success')).toContain('badge-ok');
    expect(refundBadgeClass('failed')).toContain('badge-warn');
    expect(refundBadgeClass('processing')).not.toContain('badge-ok');
    expect(refundBadgeClass('processing')).not.toContain('badge-warn');
  });

  it('只有 processing 能人工确认', () => {
    expect(canConfirmRefund('processing')).toBe(true);
    expect(canConfirmRefund('requested')).toBe(false);
    expect(canConfirmRefund('success')).toBe(false);
    expect(canConfirmRefund('failed')).toBe(false);
  });
});

describe('发起退款表单校验', () => {
  it('订单号与原因都必填，纯空格算空', () => {
    expect(validateRefundForm('', '重复扣款')).toBe('请填写订单号');
    expect(validateRefundForm('   ', '重复扣款')).toBe('请填写订单号');
    expect(validateRefundForm('202611160001', '   ')).toContain('请填写退款原因');
  });

  it('通过时返回空串', () => {
    expect(validateRefundForm('202611160001', '用户投诉未开通')).toBe('');
  });
});

describe('发起退款错误文案', () => {
  it('已退过款要原样告诉人，不能折成「请重试」', () => {
    const dup = new ApiError(400, 'service: 订单 202611160001 已退过款');
    expect(refundRequestErrorText(dup)).toBe('该订单已经退过款，同一订单只能退一次');
  });

  it('其余后端业务文案照旧透出', () => {
    expect(refundRequestErrorText(new ApiError(400, '订单 202611160001 不存在'))).toBe(
      '订单 202611160001 不存在',
    );
  });

  it('服务端故障只给兜底文案，不把 SQL 原文抛给运营', () => {
    expect(refundRequestErrorText(new ApiError(9500, 'sql: connection refused'))).toBe(
      '服务端异常，请稍后重试',
    );
  });
});
