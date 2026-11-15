/**
 * ImageField：图片字段编辑器。
 *
 * 三条路都通向同一个字符串字段：
 *   1. 直接粘贴外链
 *   2. 选本地图片上传（服务端等比压缩 1600、JPEG q82、剥 EXIF）
 *   3. 从「已上传」图库里挑一张（MediaPicker）
 *
 * 布局固定为 [输入框][选择][上传][缩略图]：输入框贴最左，和其他字段左缘对齐；
 * 缩略图放最右，不让图片字段比其他字段窄一截。
 */
import { useRef, useState } from 'react';
import { MediaPicker } from '@/components/ui/MediaPicker';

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
  const [picking, setPicking] = useState(false);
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
      <input
        value={value}
        aria-label={ariaLabel}
        onChange={(e) => onChange(e.target.value)}
        placeholder="图片地址，或右侧选择/上传"
        className="ctl min-w-0 flex-1"
      />
      <button type="button" onClick={() => setPicking(true)} className="row-act shrink-0">
        选择
      </button>
      <button
        type="button"
        disabled={busy}
        onClick={() => fileRef.current?.click()}
        className="btn btn-ghost h-(--sf-control-height) shrink-0 px-3 text-mini"
      >
        {busy ? '上传中…' : '上传'}
      </button>
      {value ? (
        <img
          src={value}
          alt=""
          className="h-(--sf-control-height) w-(--sf-control-height) shrink-0 rounded-tiny bg-tile2 object-cover"
          onError={(e) => {
            e.currentTarget.style.visibility = 'hidden';
          }}
        />
      ) : (
        <span className="h-(--sf-control-height) w-(--sf-control-height) shrink-0 rounded-tiny bg-tile2" />
      )}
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
      <MediaPicker open={picking} onClose={() => setPicking(false)} onPick={onChange} />
    </div>
  );
}

function readCookie(name: string): string | null {
  const hit = document.cookie.split('; ').find((c) => c.startsWith(`${name}=`));
  return hit ? hit.slice(name.length + 1) : null;
}
