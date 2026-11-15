/**
 * MediaPicker：选图弹层。
 *
 * 把"上传一张新的"和"从传过的里挑"合成一个入口——
 * 之前这两个动作是两个并排按钮，塞在图片字段里又挤又难看。
 * 现在只有一个按钮，点开这个弹层，右上角就是上传。
 */
import { useEffect, useRef, useState } from 'react';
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
  const [busy, setBusy] = useState(false);
  const fileRef = useRef<HTMLInputElement>(null);

  const reload = () => {
    void api
      .get<{ list: Uploaded[] }>('uploads')
      .then((res) => setList(res.list ?? []))
      .catch(() => setError('读取图库失败'));
  };

  useEffect(() => {
    if (!open) return;
    setError('');
    reload();
  }, [open]);

  async function upload(file: File) {
    setBusy(true);
    setError('');
    try {
      const body = new FormData();
      body.append('file', file);
      const resp = await fetch('/admin/api/upload', {
        method: 'POST',
        body,
        credentials: 'include',
        // CSRF 双提交：cookie 里的 token 原样回给服务端
        headers: { 'X-CSRF-Token': readCookie('sf_csrf') ?? '' },
      });
      const env = await resp.json();
      if (env.code !== 200) throw new Error(env.msg || '上传失败');
      onPick(env.data.url as string);
      onClose();
    } catch (err) {
      setError(err instanceof Error ? err.message : '上传失败');
    } finally {
      setBusy(false);
      if (fileRef.current) fileRef.current.value = '';
    }
  }

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-ink/60 p-6" role="dialog" aria-modal>
      <div className="flex max-h-full w-full max-w-3xl flex-col overflow-hidden rounded-tile bg-tile shadow-pop">
        <div className="pane-head">
          <h3 className="text-sm font-bold text-fg">选择图片</h3>
          <span className="ml-2 font-mono text-kicker text-fg3">{list.length}</span>
          <span className="flex-1" />
          {error ? <span className="text-xs text-tomato">{error}</span> : null}
          <button
            type="button"
            disabled={busy}
            onClick={() => fileRef.current?.click()}
            className="btn btn-primary h-7 text-mini"
          >
            {busy ? '上传中…' : '上传新图'}
          </button>
          <button type="button" className="btn btn-ghost h-7 text-mini" onClick={onClose}>
            关闭
          </button>
        </div>

        <div className="scroll-stable pane-body p-3">
          {list.length === 0 ? (
            <p className="empty">还没有上传过图片，点右上角「上传新图」</p>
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

        <input
          ref={fileRef}
          type="file"
          accept="image/jpeg,image/png,image/gif"
          className="hidden"
          onChange={(e) => {
            const f = e.target.files?.[0];
            if (f) void upload(f);
          }}
        />
      </div>
    </div>
  );
}

function readCookie(name: string): string | null {
  const hit = document.cookie.split('; ').find((c) => c.startsWith(`${name}=`));
  return hit ? hit.slice(name.length + 1) : null;
}
