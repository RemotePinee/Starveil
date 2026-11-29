/**
 * 合并/拆分审计列表。
 *
 * 行内"撤销拆分"把这次合并回滚：把 merge_vod_ids 里的 vod 从主 vod 上拆回去，
 * 播放列表按合并前的 sid 复原（后端按 merge_id 拿审计记录做逆向）。
 *
 * 已撤销的行禁止再点，按钮置灰并标"已撤销"。
 */
import { DataTable, type Column } from '@/components/ui/DataTable';
import type { MergeAudit } from './merge-api';

export function MergeAuditList({
  rows,
  loading,
  busy,
  onUndo,
}: {
  rows: MergeAudit[];
  loading?: boolean;
  busy?: boolean;
  onUndo: (row: MergeAudit) => void;
}) {
  const columns: Column<MergeAudit>[] = [
    { key: 'created_at', label: '时间', width: 'w-32' },
    { key: 'target_name', label: '主 vod', strong: true },
    { key: 'target_vod_id', label: '主 ID', width: 'w-20', numeric: true },
    {
      key: 'merged_vod_ids',
      label: '被并 vod',
      render: (row) => row.merged_vod_ids.map((id) => `#${id}`).join(', '),
    },
    { key: 'operator', label: '操作人', width: 'w-24' },
    {
      key: 'undone_at',
      label: '状态',
      width: 'w-24',
      render: (row) =>
        row.undone_at ? (
          <span className="text-fg3">已撤销</span>
        ) : (
          <span className="text-success">已合并</span>
        ),
    },
    {
      key: 'merge_id',
      label: '操作',
      width: 'w-28',
      sortable: false,
      render: (row) => (
        <button
          type="button"
          className="btn btn-secondary btn-sm"
          disabled={busy || Boolean(row.undone_at)}
          onClick={() => onUndo(row)}
        >
          撤销拆分
        </button>
      ),
    },
  ];

  return (
    <DataTable<MergeAudit>
      columns={columns}
      rows={rows}
      idKey="merge_id"
      loading={loading}
      empty="还没有合并记录"
      caption="合并审计"
    />
  );
}
