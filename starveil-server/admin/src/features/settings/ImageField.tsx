/**
 * ImageField：图片字段编辑器。
 *
 * 之前设置页只有"填 URL"这一条路，运营得先把图传到别处。
 * 现在给两件事：直接选本地图片上传（服务端会等比压缩、剥 EXIF），
 * 或者继续粘外链——两者最终都写回同一个字符串字段。
 */
import { useRef, useState } from 'react';

export function ImageField({
  value,
  onChange,
  ariaLabel,
}: {
  value: string;
  onChange: (v: string) => void;
  ariaLabel?: string;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const fileRef = useRef<HTMLInputElement>(null);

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
      onChange(env.data.url as string);
    } catch (err) {
      setError(err instanceof Error ? err.message : '上传失败');
    } finally {
      setBusy(false);
      if (fileRef.current) fileRef.current.value = '';
    }
  }

  return (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      {value ? (
        <img
          src={value}
          alt=""
          className="h-8 w-8 shrink-0 rounded-tiny bg-tile2 object-cover"
          onError={(e) => {
            e.currentTarget.style.visibility = 'hidden';
          }}
        />
      ) : (
        <span className="h-8 w-8 shrink-0 rounded-tiny bg-tile2" />
      )}
      <input
        value={value}
        aria-label={ariaLabel}
        onChange={(e) => onChange(e.target.value)}
        placeholder="图片地址，或点右侧上传"
        className="h-(--sf-control-height) min-w-0 flex-1 rounded-control bg-tile px-2 text-sm text-fg outline-none"
      />
      <button
        type="button"
        disabled={busy}
        onClick={() => fileRef.current?.click()}
        className="row-act shrink-0"
      >
        {busy ? '上传中…' : '上传'}
      </button>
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
      {error ? <span className="shrink-0 text-kicker text-tomato">{error}</span> : null}
    </div>
  );
}

function readCookie(name: string): string | null {
  const hit = document.cookie.split('; ').find((c) => c.startsWith(`${name}=`));
  return hit ? hit.slice(name.length + 1) : null;
}
