/**
 * 撤销别名：选 promote 还是 new_vod。
 *
 * 后端 collect/aliases/undo 支持两种 mode：
 * - promote：别名 vod 与主 vod 是同一部片（误识别），把别名 vod 提升为独立条目；
 * - new_vod：别名 vod 与主 vod 其实是不同作品（同名不同剧），把源 vod_id 重新放出去，
 *   等下一轮采集时生成一条新 vod（draft 状态），由采集把集数、封面补齐。
 *
 * 默认 promote——大多数情况别名确实是同一部片；选 new_vod 才会走"拆成新剧"的路径。
 */
import { useEffect, useState } from 'react';
import { Modal } from '@/components/ui/Modal';
import type { AliasRow } from './merge-api';

export function AliasUndoDialog({
  row,
  busy,
  onClose,
  onConfirm,
}: {
  row: AliasRow | null;
  busy?: boolean;
  onClose: () => void;
  onConfirm: (mode: 'promote' | 'new_vod') => void;
}) {
  const [mode, setMode] = useState<'promote' | 'new_vod'>('promote');

  useEffect(() => {
    if (row) setMode('promote');
  }, [row]);

  if (!row) return null;

  return (
    <Modal open onClose={onClose} title={`撤销别名「${row.alias_name}」`}>
      <div className="space-y-4">
        <p className="text-sm text-fg2">
          这条别名指向主 vod「{row.primary_name}」。撤销方式取决于它们是否同一部片：
        </p>

        <div className="space-y-2">
          <div className="flex cursor-pointer items-start gap-2 rounded-md border border-line p-3 hover:bg-tile2">
            <input
              type="radio"
              id="undo-mode-promote"
              name="undo-mode"
              aria-label="同一部片，提升为独立条目"
              checked={mode === 'promote'}
              onChange={() => setMode('promote')}
              disabled={busy}
            />
            <label htmlFor="undo-mode-promote" className="flex-1 cursor-pointer text-sm">
              <span className="font-medium">同一部片 · 提升为独立条目</span>
              <span className="block text-xs text-fg3">
                把 #{row.alias_vod_id} 从主 vod 拆出来，保留它原有的 vod_id、封面、剧集与用户数据。
              </span>
            </label>
          </div>

          <div className="flex cursor-pointer items-start gap-2 rounded-md border border-line p-3 hover:bg-tile2">
            <input
              type="radio"
              id="undo-mode-new-vod"
              name="undo-mode"
              aria-label="不同作品，等采集补集"
              checked={mode === 'new_vod'}
              onChange={() => setMode('new_vod')}
              disabled={busy}
            />
            <label htmlFor="undo-mode-new-vod" className="flex-1 cursor-pointer text-sm">
              <span className="font-medium">不同作品 · 等采集补集</span>
              <span className="block text-xs text-fg3">
                同名不同剧。先把源 vod_id 放出别名，下一轮采集会按 draft 重新建一条新 vod，
                集数与封面由采集补齐；新 vod 上线前在片库显示为草稿。
              </span>
            </label>
          </div>
        </div>

        <div className="flex justify-end gap-2">
          <button type="button" className="btn btn-secondary" onClick={onClose} disabled={busy}>
            取消
          </button>
          <button
            type="button"
            className="btn btn-danger"
            onClick={() => onConfirm(mode)}
            disabled={busy}
          >
            确认撤销
          </button>
        </div>
      </div>
    </Modal>
  );
}
