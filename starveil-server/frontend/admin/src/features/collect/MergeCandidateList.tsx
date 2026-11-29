/**
 * 跨源多卡组：同一部剧被多个采集源各自抓了一条 vod，需要并成一张卡。
 *
 * 展示列：片名 / 年份 / vod 数 / 活跃来源数 / 用户冲突数 / 状态 / 操作。
 * 主 vod 的选择放在确认弹窗里，列表本身不做内联编辑。
 * 驳回要填理由：避免运营随手一点把候选清掉，后端按 reason 落审计。
 */
import { DataTable, type Column } from '@/components/ui/DataTable';
import type { MergeCandidate } from './merge-api';

const STATUS_TEXT: Record<MergeCandidate['status'], string> = {
  pending: '待处理',
  merged: '已合并',
  rejected: '已驳回',
};

export function MergeCandidateList({
  rows,
  loading,
  onMerge,
  onReject,
  busy,
}: {
  rows: MergeCandidate[];
  loading?: boolean;
  busy?: boolean;
  onMerge: (row: MergeCandidate) => void;
  onReject: (row: MergeCandidate) => void;
}) {
  const columns: Column<MergeCandidate>[] = [
    { key: 'vod_name', label: '片名', strong: true },
    { key: 'vod_year', label: '年份', width: 'w-20' },
    { key: 'vod_count', label: 'VOD 数', width: 'w-20', numeric: true },
    { key: 'sources_count', label: '来源数', width: 'w-20', numeric: true },
    {
      key: 'conflict_users',
      label: '用户冲突',
      width: 'w-24',
      numeric: true,
      render: (row) =>
        row.conflict_users > 0 ? (
          <span className="text-warn">{row.conflict_users}</span>
        ) : (
          <span className="text-fg3">0</span>
        ),
    },
    {
      key: 'status',
      label: '状态',
      width: 'w-20',
      render: (row) => (
        <span className={row.status === 'pending' ? 'text-fg' : 'text-fg3'}>
          {STATUS_TEXT[row.status]}
        </span>
      ),
    },
    {
      key: 'group_id',
      label: '操作',
      width: 'w-32',
      sortable: false,
      render: (row) =>
        row.status === 'pending' ? (
          <span className="flex gap-1">
            <button
              type="button"
              className="btn btn-primary btn-sm"
              disabled={busy}
              onClick={() => onMerge(row)}
            >
              合并
            </button>
            <button
              type="button"
              className="btn btn-secondary btn-sm"
              disabled={busy}
              onClick={() => onReject(row)}
            >
              驳回
            </button>
          </span>
        ) : (
          <span className="text-fg3">—</span>
        ),
    },
  ];

  return (
    <DataTable<MergeCandidate>
      columns={columns}
      rows={rows}
      idKey="group_id"
      loading={loading}
      empty="没有待合并的跨源候选"
      caption="跨源多卡候选"
    />
  );
}
