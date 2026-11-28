/**
 * 跨源多卡组：同一部剧被多个采集源各自抓了一条 vod，需要并成一张卡。
 *
 * 展示列：片名 / 年份 / vod 数 / 活跃来源数 / 用户冲突数 / 操作。
 * 主 vod 的选择放在确认弹窗里，列表本身不做内联编辑。
 */
import { DataTable, type Column } from '@/components/ui/DataTable';
import type { MergeCandidate } from './merge-api';

export function MergeCandidateList({
  rows,
  loading,
  onMerge,
}: {
  rows: MergeCandidate[];
  loading?: boolean;
  onMerge: (row: MergeCandidate) => void;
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
      key: 'group_id',
      label: '操作',
      width: 'w-28',
      render: (row) => (
        <button
          type="button"
          className="btn btn-primary btn-sm"
          onClick={() => onMerge(row)}
        >
          合并
        </button>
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
