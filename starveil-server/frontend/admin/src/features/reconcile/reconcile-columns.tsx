/**
 * 对账差异列表的列定义。
 *
 * 与退款页同一个拆法：列只负责展示，不持有状态。
 *
 * 单元格必须单行（data.css 给 td 写死了行高 + ellipsis），所以：
 * - 「处置」列放短句，完整口径挂 title，鼠标停留就能看到原话；
 * - 备注、平台状态这类自由文本也挂 title，截断时不丢信息。
 */
import type { Column } from '@/components/ui/DataTable';
import { yuanText } from '@/features/pay/money';
import {
  orderStatusText,
  reconcileKindAction,
  reconcileKindHint,
  reconcileKindText,
  type ReconcileRow,
} from './reconcile-utils';

/** 空字段统一显示破折号：空白单元格看起来像「加载失败」。 */
function text(value: string): string {
  return value === '' ? '—' : value;
}

export const RECONCILE_COLUMNS: Column<ReconcileRow>[] = [
  { key: 'order_no', label: '单号', strong: true },
  { key: 'kind', label: '类型', render: (row) => reconcileKindText(row.kind) },
  {
    key: 'local_status',
    label: '本地状态',
    width: 'w-24',
    render: (row) => orderStatusText(row.local_status),
  },
  {
    key: 'platform_status',
    label: '平台状态',
    width: 'w-24',
    render: (row) => <span title={row.platform_status}>{orderStatusText(row.platform_status)}</span>,
  },
  {
    key: 'local_amount_cents',
    label: '本地金额',
    numeric: true,
    width: 'w-24',
    render: (row) => yuanText(row.local_amount_cents),
  },
  {
    key: 'platform_amount_cents',
    label: '平台金额',
    numeric: true,
    width: 'w-24',
    render: (row) => yuanText(row.platform_amount_cents),
  },
  { key: 'day', label: '归属日', width: 'w-28' },
  {
    key: 'note',
    label: '备注',
    render: (row) => <span title={row.note}>{text(row.note)}</span>,
  },
  {
    key: 'action',
    label: '处置',
    sortable: false,
    render: (row) => (
      <span className="text-mini text-fg2" title={reconcileKindHint(row.kind)}>
        {reconcileKindAction(row.kind)}
      </span>
    ),
  },
];
