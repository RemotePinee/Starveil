/**
 * 退款页的纯函数：状态词表、徽标分档、表单校验、错误文案。
 *
 * 抽出来是为了能测：这些映射错了运营就会看错单子（把「处理中」当成「已退款」，
 * 于是用户没收到钱、后台却显示已完成），而这类错误在组件里只能靠肉眼发现。
 */
import { ApiError } from '@/lib/api';
import { errorText } from '@/lib/errors';

/** 与后端 admin/api/refunds 的行结构逐字对齐。 */
export type RefundRow = {
  id: number;
  order_no: string;
  refund_no: string;
  amount_cents: number;
  reason: string;
  status: string;
  operator: string;
  platform_msg: string;
  created_at: string;
  updated_at: string;
  username: string;
};

/** 下拉筛选项；value 为空串表示不过滤（后端 status 传空即全部）。 */
export const REFUND_STATUS_OPTIONS = [
  { value: '', label: '全部状态' },
  { value: 'requested', label: '已申请' },
  { value: 'processing', label: '处理中' },
  { value: 'success', label: '成功' },
  { value: 'failed', label: '失败' },
];

/** 状态 → 中文。与筛选项用同一套说法，避免「筛选用成功、行里写已退款」对不上。 */
const STATUS_TEXT: Record<string, string> = {
  requested: '已申请',
  processing: '处理中',
  success: '成功',
  failed: '失败',
};

export function refundStatusText(status: string): string {
  if (status === '') return '—';
  return STATUS_TEXT[status] ?? status;
}

/**
 * 徽标分档：成功绿、失败红、其余中性。
 *
 * 不用红色标「已申请 / 处理中」——那是流程的正常中间态，
 * 一屏红色会让运营以为整批退款都出事了。
 */
export function refundBadgeClass(status: string): string {
  if (status === 'success') return 'badge badge-ok w-16 justify-center';
  if (status === 'failed') return 'badge badge-warn w-16 justify-center';
  return 'badge w-16 justify-center';
}

/**
 * 只有 processing 能人工确认。
 *
 * requested 是刚建单、平台还在处理；success 已完成（重复确认虽幂等，但没有意义）；
 * failed 要重新发起退款，不是确认。
 */
export function canConfirmRefund(status: string): boolean {
  return status === 'processing';
}

/**
 * 只有 failed 能重新发起。
 *
 * failed 是平台**这一次**拒绝（余额不足、单笔超限、风控），钱一分没退、订单还是 paid，
 * 所以补足之后可以再提一次：后端会复用这一行、换一个新的 refund_no 重新走到平台上，
 * 不会多建一笔退款单。requested / processing / success 都不行——那三种状态下钱可能已经在退，
 * 再发起一次就是重复退款。
 */
export function canReopenRefund(status: string): boolean {
  return status === 'failed';
}

/**
 * 表单校验：返回空串表示通过。
 *
 * 订单号必填——后端按单号找订单，空串只会换来一句「订单不存在」。
 * 原因也必填：退款单要进对账与客诉复盘，没有原因的单子事后没人说得清为什么退。
 */
export function validateRefundForm(orderNo: string, reason: string): string {
  if (orderNo.trim() === '') return '请填写订单号';
  if (reason.trim() === '') return '请填写退款原因（写进退款单，财务对账与客诉复盘都要看）';
  return '';
}

/**
 * 发起退款的错误文案。
 *
 * errorText 会把带后端包装前缀（`service: …`）的文案折成通用提示，这个默认行为是对的；
 * 但退款链路上的拒绝都是**操作指令**，重试永远不会成功：
 * 处理中要先去商户后台点完退款、已完成说明钱已经退过、已退过款是重复提交。
 * 折成「请重试」只会让人反复点同一颗按钮。
 *
 * 判断顺序不能换：「已退款完成」里也含「已退款」，后两条必须排在前面先命中。
 */
export function refundRequestErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.message.includes('退款正在处理中')) {
      return '该订单有一笔退款正在处理中：请先到商户后台完成退款，再回来点「确认已退款」';
    }
    if (err.message.includes('已退款完成')) {
      return '该订单已经退款完成，不能再退一次（钱已退回，无需重复操作）';
    }
    if (err.message.includes('已退过款')) {
      return '该订单已经退过款，或退款单刚被其它操作改过：刷新列表确认最新状态再操作';
    }
  }
  return errorText(err, '发起退款失败，请重试');
}
