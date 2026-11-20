import { describe, expect, it } from 'vitest';
import { ApiError } from '@/lib/api';
import {
  REFUND_STATUS_OPTIONS,
  canConfirmRefund,
  canReopenRefund,
  refundBadgeClass,
  refundConfirmErrorText,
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

  it('processing 与 requested 都能人工确认，success / failed 不行', () => {
    expect(canConfirmRefund('processing')).toBe(true);
    // requested 必须给入口：平台可能已受理而本地落账失败，这张单否则永远没有按钮
    expect(canConfirmRefund('requested')).toBe(true);
    expect(canConfirmRefund('success')).toBe(false);
    // failed 是平台拒绝、钱一分没退，只能重新发起
    expect(canConfirmRefund('failed')).toBe(false);
    expect(canConfirmRefund('')).toBe(false);
  });

  it('只有 failed 能重新发起，processing 不给（钱可能已经在退）', () => {
    expect(canReopenRefund('failed')).toBe(true);
    expect(canReopenRefund('processing')).toBe(false);
    expect(canReopenRefund('requested')).toBe(false);
    expect(canReopenRefund('success')).toBe(false);
    expect(canReopenRefund('')).toBe(false);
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
  it('处理中的单要指去商户后台，不能折成「请重试」', () => {
    const running = new ApiError(
      400,
      'service: 订单 202611160001 的退款正在处理中（需在商户后台完成退款后点确认）',
    );
    expect(refundRequestErrorText(running)).toBe(
      '该订单有一笔退款正在处理中：请先到商户后台完成退款，再回来点「确认已退款」',
    );
  });

  it('已退款完成与已退过款是两句不同的话，各自给出下一步', () => {
    const done = new ApiError(400, 'service: 订单 202611160001 已退款完成，不能重复退款');
    expect(refundRequestErrorText(done)).toBe(
      '该订单已经退款完成，不能再退一次（钱已退回，无需重复操作）',
    );
    const dup = new ApiError(400, 'service: 订单 202611160001 已退过款');
    expect(refundRequestErrorText(dup)).toBe(
      '该订单已经退过款，或退款单刚被其它操作改过：刷新列表确认最新状态再操作',
    );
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

describe('确认退款错误文案', () => {
  it('平台拒绝过的单：指向重新发起，而不是让人反复点确认', () => {
    const rejected = new ApiError(400, '这张退款单是平台拒绝的，钱一分没退，请先重新发起');
    expect(refundConfirmErrorText(rejected)).toBe(
      '平台拒绝，请先重新发起（钱一分没退，这张单不能直接确认）',
    );
  });

  it('本地没落账（409）：指去商户后台核对流水并填流水号', () => {
    const pending = new ApiError(
      409,
      '平台已受理但本地未落账，请先在商户后台核对流水再确认',
    );
    expect(refundConfirmErrorText(pending)).toContain('核对这笔流水');
    expect(refundConfirmErrorText(pending)).toContain('平台流水号');
  });

  it('后端包装过的原文兜底成通用文案，不把 mysql 细节抛给运营', () => {
    expect(refundConfirmErrorText(new ApiError(9500, 'service: 确认退款失败: mysql: dial tcp'))).toBe(
      '服务端异常，请稍后重试',
    );
  });
});

describe('发起退款遇到"已受理但本地没落账"', () => {
  it('409 要指向确认入口并提示填流水号，不能折成请重试', () => {
    const settleFailed = new ApiError(409, '平台已受理但本地未落账，请核对平台流水后确认');
    expect(refundRequestErrorText(settleFailed)).toContain('平台流水号');
    expect(refundRequestErrorText(settleFailed)).toContain('核对流水');
  });
});
