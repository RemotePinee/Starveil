/**
 * 退款列表的列定义。
 *
 * 从页面文件里拆出来：列定义只做「数据 → 一段展示」，不持有任何状态，
 * 留在页面里会把表单与分页挤到 450 行线附近。
 *
 * 单元格必须单行：表格 tbody td 写死了行高 + ellipsis（见 data.css），
 * 双行内容会被裁掉半截，长文本一律用 title 承载全文。
 */
import type { Column } from '@/components/ui/DataTable';
import { yuanText } from '@/features/pay/money';
import { refundBadgeClass, refundStatusText, type RefundRow } from './refund-utils';

/** 空字段统一显示破折号：空白单元格看起来像「加载失败」。 */
function text(value: string): string {
  return value === '' ? '—' : value;
}

export const REFUND_COLUMNS: Column<RefundRow>[] = [
  { key: 'order_no', label: '单号', strong: true },
  { key: 'username', label: '用户', width: 'w-24', render: (row) => text(row.username) },
  {
    key: 'amount_cents',
    label: '金额',
    numeric: true,
    width: 'w-24',
    render: (row) => yuanText(row.amount_cents),
  },
  {
    key: 'reason',
    label: '原因',
    render: (row) => <span title={row.reason}>{text(row.reason)}</span>,
  },
  {
    key: 'status',
    label: '状态',
    width: 'w-24',
    render: (row) => (
      <span className={refundBadgeClass(row.status)}>{refundStatusText(row.status)}</span>
    ),
  },
  { key: 'operator', label: '操作人', width: 'w-28', render: (row) => text(row.operator) },
  {
    key: 'platform_msg',
    label: '平台信息',
    // 平台返回的原文（"需在商户后台手动退款"这类）是运营判断下一步的依据，别翻译
    render: (row) => <span title={row.platform_msg}>{text(row.platform_msg)}</span>,
  },
  {
    key: 'created_at',
    label: '申请时间',
    render: (row) => <span title={`更新于 ${text(row.updated_at)}`}>{text(row.created_at)}</span>,
  },
];
