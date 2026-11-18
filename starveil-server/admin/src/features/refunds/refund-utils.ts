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
 * 能人工确认的状态：processing 与 requested。
 *
 * processing 是平台已受理（或平台没有退款接口、运营已在商户后台退完），点确认即可落账。
 * requested 也必须给入口：它表示单建好了但本地没见过落账成功的凭据——平台可能确实
 * 受理了而本地落账失败。不给按钮，这张单会永远停在列表里没有下一步，只能改库。
 * 这种单确认时必须带商户后台核对过的平台流水号（后端强制校验）。
 * success 重复确认没有意义；failed 是平台明确拒绝、钱一分没退，要重新发起，不是确认。
 */
export function canConfirmRefund(status: string): boolean {
  return status === 'processing' || status === 'requested';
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
    if (err.message.includes('未落账')) {
      return '平台已受理、本地未落账：请到商户后台核对流水，再点「确认已退款」并填写平台流水号';
    }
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

/**
 * 确认退款的错误文案。
 *
 * 两种拒绝都是**操作指令**，被 errorText 折成「确认退款失败，请重试」就等于
 * 让运营在同一个按钮上反复点：
 * - 平台拒绝过 → 这张单不能确认，先「重新发起」；
 * - 平台已受理但本地没落账（后端回 409）→ 去商户后台核对流水，填上流水号再确认。
 *
 * 后端文案里带 mysql: 前缀，errorText 会判成"不是写给人看的"而兜底，
 * 所以这里按关键片段自己映射，而不是指望透传。
 */
export function refundConfirmErrorText(err: unknown): string {
  if (err instanceof ApiError) {
    if (err.message.includes('平台拒绝')) {
      return '平台拒绝，请先重新发起（钱一分没退，这张单不能直接确认）';
    }
    if (err.message.includes('核对流水') || err.message.includes('未落账')) {
      return '平台已受理、本地未落账：请到商户后台核对这笔流水，填上平台流水号后再点确认';
    }
  }
  return errorText(err, '确认退款失败，请重试');
}
