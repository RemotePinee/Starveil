/**
 * 对账页的纯函数：差异类型词表、处置口径、归属日默认值、运行错误文案。
 *
 * 处置提示单独成函数是因为它决定运营下一步做什么：
 * 「平台已支付本地未记」要人工补单，「本地已发权益平台未付」要考虑收回，
 * 「金额不一致」则绝对不能照着某一侧直接补发——三句话不能混。
 */
import { ApiError } from '@/lib/api';
import { errorText } from '@/lib/errors';

/** 与后端 admin/api/reconcile 的行结构逐字对齐。 */
export type ReconcileRow = {
  id: number;
  order_no: string;
  kind: string;
  local_status: string;
  platform_status: string;
  local_amount_cents: number;
  platform_amount_cents: number;
  day: string;
  note: string;
  created_at: string;
};

/** 下拉筛选项；value 为空串表示不过滤（后端 kind 传空即全部）。 */
export const RECONCILE_KIND_OPTIONS = [
  { value: '', label: '全部类型' },
  { value: 'missing_paid', label: '平台已支付本地未记' },
  { value: 'platform_unpaid', label: '本地已发权益平台未付' },
  { value: 'amount_mismatch', label: '金额不一致' },
];

const KIND_TEXT: Record<string, string> = {
  missing_paid: '平台已支付本地未记',
  platform_unpaid: '本地已发权益平台未付',
  amount_mismatch: '金额不一致',
};

export function reconcileKindText(kind: string): string {
  if (kind === '') return '—';
  return KIND_TEXT[kind] ?? kind;
}

/**
 * 表格里单行展示的处置短句。
 *
 * 这个页面只负责把差异摆出来，不提供一键修复：补单、退款、收回权益都会
 * 动钱和用户权益，必须先人工核实。所以每行都自带「下一步做什么」，
 * 否则运营看到「金额不一致」只会发愣。
 */
const KIND_ACTION: Record<string, string> = {
  missing_paid: '查平台确认到账后人工补单',
  platform_unpaid: '核对后退款或收回权益',
  amount_mismatch: '金额不符，勿自动补发',
};

export function reconcileKindAction(kind: string): string {
  return KIND_ACTION[kind] ?? '先查日志再人工处理';
}

/** 鼠标停留时给出的完整口径：表格单行放不下原话，但处置的分寸不能丢。 */
const KIND_HINT: Record<string, string> = {
  missing_paid: '先查支付平台，确认真实到账后人工补单',
  platform_unpaid: '核对后决定是否退款或收回权益',
  amount_mismatch: '金额不符，不要自动补发',
};

export function reconcileKindHint(kind: string): string {
  return KIND_HINT[kind] ?? '未知差异类型，先查服务日志再处理';
}

const ORDER_STATUS_TEXT: Record<string, string> = {
  pending: '待支付',
  paid: '已支付',
  unpaid: '未支付',
  closed: '已关闭',
  failed: '失败',
  refunded: '已退款',
};

/** 订单/平台状态 → 中文；认不出的原样显示，平台侧状态值域由支付平台决定。 */
export function orderStatusText(status: string): string {
  if (status === '') return '—';
  return ORDER_STATUS_TEXT[status] ?? status;
}

/**
 * yesterday 返回本地时区的「昨天」，格式 YYYY-MM-DD。
 *
 * 不用 toISOString().slice(0,10)：那是 UTC 日期，东八区晚上 8 点之后
 * 给出的还是「今天」，对账范围直接错一天。setDate 走本地日历，跨月跨年也对。
 */
export function yesterday(now: Date = new Date()): string {
  const d = new Date(now.getFullYear(), now.getMonth(), now.getDate());
  d.setDate(d.getDate() - 1);
  const month = String(d.getMonth() + 1).padStart(2, '0');
  const day = String(d.getDate()).padStart(2, '0');
  return `${d.getFullYear()}-${month}-${day}`;
}

/**
 * 跑对账的错误文案。
 *
 * 未配置支付渠道时后端回 9500 + 「支付未配置，无法对账」。errorText 按码映射会
 * 折成「服务端异常」——那是给真实故障用的兜底，而这条是运营自己能修的问题，
 * 必须告诉他去哪修。
 */
export function reconcileRunErrorText(err: unknown): string {
  if (err instanceof ApiError && /未配置支付|支付未配置/.test(err.message)) {
    return '支付未配置，无法对账：请先到「支付渠道」页配置商户参数';
  }
  return errorText(err, '对账失败，请重试');
}
