/**
 * 同源别名列表：同一采集源内部识别出的重复条目（不同 vod_id，同片）。
 *
 * 与跨源合并不同：同源只记别名，不做 vod 合并、不动播放列表。
 * 别名的作用是列表/搜索去重——主 vod 出，别名 vod 不出。
 *
 * 撤销走 collect/aliases/undo：
 * - promote：把别名 vod 提升为独立条目，保留其原 vod_id 与用户数据；
 * - new_vod：把源 vod_id 重新拉一条新 vod（下一次采集会再造一个），原别名留作审计。
 */
import { DataTable, type Column } from '@/components/ui/DataTable';
import type { AliasRow } from './merge-api';

export function DuplicateAliasList({
  rows,
  loading,
  onUndo,
  busy,
}: {
  rows: AliasRow[];
  loading?: boolean;
  busy?: boolean;
  onUndo: (row: AliasRow) => void;
}) {
  const columns: Column<AliasRow>[] = [
    { key: 'alias_name', label: '别名条目', strong: true },
    { key: 'alias_vod_id', label: '别名 ID', width: 'w-20', numeric: true },
    { key: 'primary_name', label: '指向主条目' },
    { key: 'primary_vod_id', label: '主 ID', width: 'w-20', numeric: true },
    {
      key: 'kind',
      label: '来源',
      width: 'w-20',
      render: (row) => (row.kind === 'auto' ? '自动' : '手动'),
    },
    { key: 'created_at', label: '记录时间', width: 'w-32' },
    {
      key: 'alias_vod_id_action',
      label: '操作',
      width: 'w-28',
      sortable: false,
      render: (row) => (
        <button
          type="button"
          className="btn btn-secondary btn-sm"
          disabled={busy}
          onClick={() => onUndo(row)}
        >
          撤销
        </button>
      ),
    },
  ];

  return (
    <DataTable<AliasRow>
      columns={columns}
      rows={rows}
      idKey="alias_vod_id"
      loading={loading}
      empty="暂无别名记录"
      caption="同源别名"
    />
  );
}
