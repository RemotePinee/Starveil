/**
 * MediaPicker：从"已上传的图"里挑一张。
 *
 * 之前只能上传新图或手粘地址，传过的图没有入口再选一次。
 * 这里直接读 /admin/api/uploads（服务端按 YYYYMM 目录列出），
 * 点一张就回填到字段，右上角还能继续传新图。
 */
import { useEffect, useState } from 'react';
import { api } from '@/lib/api';

type Uploaded = { url: string; size: number; time: string };

export function MediaPicker({
  open,
  onClose,
  onPick,
}: {
  open: boolean;
  onClose: () => void;
  onPick: (url: string) => void;
}) {
  const [list, setList] = useState<Uploaded[]>([]);
  const [error, setError] = useState('');

  useEffect(() => {
    if (!open) return;
    setError('');
    void api
      .get<{ list: Uploaded[] }>('uploads')
      .then((res) => setList(res.list ?? []))
      .catch(() => setError('读取图库失败'));
  }, [open]);

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-ink/60 p-6" role="dialog" aria-modal>
      <div className="flex max-h-full w-full max-w-3xl flex-col overflow-hidden rounded-tile bg-tile shadow-pop">
        <div className="pane-head">
          <h3 className="text-sm font-bold text-fg">选择图片</h3>
          <span className="ml-2 font-mono text-kicker text-fg3">{list.length}</span>
          <span className="flex-1" />
          {error ? <span className="text-xs text-tomato">{error}</span> : null}
          <button type="button" className="btn btn-ghost" onClick={onClose}>
            关闭
          </button>
        </div>

        <div className="scroll-stable pane-body p-3">
          {list.length === 0 ? (
            <p className="empty">还没有上传过图片</p>
          ) : (
            <div className="grid grid-cols-4 gap-2 xl:grid-cols-6">
              {list.map((f) => (
                <button
                  key={f.url}
                  type="button"
                  onClick={() => {
                    onPick(f.url);
                    onClose();
                  }}
                  className="group flex flex-col gap-1 rounded-control p-1 text-left transition-colors hover:bg-tile2"
                >
                  <img
                    src={f.url}
                    alt=""
                    className="aspect-square w-full rounded-tiny bg-tile2 object-cover"
                    onError={(e) => {
                      e.currentTarget.style.visibility = 'hidden';
                    }}
                  />
                  <span className="truncate font-mono text-kicker text-fg3">
                    {(f.size / 1024).toFixed(0)}KB · {f.time}
                  </span>
                </button>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
