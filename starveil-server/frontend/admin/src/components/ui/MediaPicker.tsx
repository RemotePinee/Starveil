/**
 * MediaPicker：选图弹层。
 *
 * 把"上传一张新的"和"从传过的里挑"合成一个入口——
 * 之前这两个动作是两个并排按钮，塞在图片字段里又挤又难看。
 * 现在只有一个按钮，点开这个弹层，右上角就是上传。
 */
import { useEffect, useRef, useState } from 'react';
import { useToast } from '@/components/ui/Toast';
import { useConfirm } from '@/components/ui/ConfirmDialog';
import { api } from '@/lib/api';

type Uploaded = { url: string; size: number; time: string };

/** 单张图上限：与后端 UPLOAD_MAX_BYTES 的缺省值一致（12MB）。 */
const MAX_BYTES = 12 * 1024 * 1024;
/** 压缩后的最长边：客户端的卡片/海报宽度都在 320 逻辑像素内，1600 已经够 3x。 */
const MAX_EDGE = 1600;
/** 原始像素上限：再大就是误传（截图拼接/PSD 导出），浏览器也解不动。 */
const MAX_PIXELS = 10000;
const ACCEPT = ['image/jpeg', 'image/png', 'image/gif', 'image/webp'];
/** 弹层里可被 Tab 命中的元素；隐藏的 file input 由 offsetParent 过滤掉。 */
const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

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
  const toast = useToast();
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  const [error, setError] = useState('');
  // 直链输入：图库里没有、又不想上传时直接用外链（运营常从别处复制图床地址）
  const [link, setLink] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  const [busy, setBusy] = useState(false);
  const [deleting, setDeleting] = useState('');
  const confirm = useConfirm();
  const fileRef = useRef<HTMLInputElement>(null);
  const dialog = useRef<HTMLDivElement>(null);
  /*
   * onClose 是父组件里的内联箭头函数，每次渲染都换身份。放进 ref，
   * 下面的焦点 effect 才能只依赖 open：否则父组件一重渲染就重跑 effect，
   * 焦点会被反复搬回第一个按钮。
   */
  const closeRef = useRef(onClose);
  useEffect(() => {
    closeRef.current = onClose;
  });

  const reload = () => {
    void api
      .get<{ list: Uploaded[] }>('uploads')
      .then((res) => setList(res.list ?? []))
      .catch(() => setError('读取图库失败，请稍后重试'));
  };

  useEffect(() => {
    if (!open) return;
    setError('');
    reload();
  }, [open]);

  // 弹层的键盘约定：Esc 关闭、Tab 在层内循环、开合时搬焦点
  useEffect(() => {
    if (!open) return;
    // 记住是谁打开的：关闭后焦点要还回去，否则键盘用户被丢回页面顶部
    const opener = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    const items = () => {
      const found = dialog.current?.querySelectorAll<HTMLElement>(FOCUSABLE) ?? [];
      // 隐藏的 file input、禁用按钮不算可聚焦
      return [...found].filter((el) => !el.hasAttribute('disabled') && el.offsetParent !== null);
    };

    items()[0]?.focus();

    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        e.preventDefault();
        closeRef.current();
        return;
      }
      if (e.key !== 'Tab') return;
      const focusable = items();
      const first = focusable[0];
      const last = focusable[focusable.length - 1];
      if (!first || !last) return;
      if (!dialog.current?.contains(document.activeElement)) {
        // 焦点还在层外时先拉回第一个
        e.preventDefault();
        first.focus();
      } else if (e.shiftKey && document.activeElement === first) {
        e.preventDefault();
        last.focus();
      } else if (!e.shiftKey && document.activeElement === last) {
        e.preventDefault();
        first.focus();
      }
    };

    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('keydown', onKey);
      opener?.focus();
    };
  }, [open]);

  /*
   * 删图是**硬删除**：服务端直接 os.Remove，不进回收站。
   * 图库只是素材选择器，留下的每一张都会被运营翻到，软删除等于让列表越来越脏。
   * 这里先弹一次确认（删了找不回来），成功后从本地列表摘掉，不整页重载。
   */
  async function remove(url: string) {
    const ok = await confirm({
      title: '删除这张图片？',
      body: '会直接从服务器文件夹删除，无法恢复；已经引用它的页面会变成裂图。',
      okText: '删除',
      danger: true,
    });
    if (!ok) return;
    setDeleting(url);
    setError('');
    try {
      await api.del(`uploads?path=${encodeURIComponent(url)}`);
      setList((prev) => prev.filter((f) => f.url !== url));
    } catch {
      setError('删除失败，请稍后重试');
    } finally {
      setDeleting('');
    }
  }

  async function upload(file: File) {
    // 上传中再点一次不排队：否则同一张图会传两遍
    if (busy) return;
    const invalid = validate(file);
    if (invalid) {
      setError(invalid);
      return;
    }
    setBusy(true);
    setError('');
    try {
      const body = new FormData();
      body.append('file', await prepare(file));
      const res = await api.upload<{ url?: string }>('upload', body);
      if (!res.url) throw new Error('上传失败');
      onPick(res.url);
      onClose();
    } catch (err) {
      setError(err instanceof Error && err.message ? err.message : '上传失败，请重试');
    } finally {
      setBusy(false);
      if (fileRef.current) fileRef.current.value = '';
    }
  }

  if (!open) return null;

  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-ink/60 p-6">
      <div
        ref={dialog}
        role="dialog"
        aria-modal="true"
        aria-label="选择图片"
        className="flex max-h-full w-full max-w-3xl flex-col overflow-hidden rounded-tile bg-tile shadow-pop"
      >
        <div className="pane-head">
          <h3 className="text-sm font-bold text-fg">选择图片</h3>
          <span className="ml-2 font-mono text-kicker text-fg3">{list.length}</span>
          <span className="flex-1" />
          <button
            type="button"
            disabled={busy}
            onClick={() => fileRef.current?.click()}
            className="btn btn-primary btn-sm"
          >
            {busy ? '上传中…' : '上传新图'}
          </button>
          <button type="button" className="btn btn-ghost btn-sm" onClick={onClose}>
            关闭
          </button>
        </div>

        {/* 直链优先：图库没有的图（外站图床、CDN 地址）不该逼着先下载再上传 */}
        <div className="flex items-center gap-2 border-b border-soft px-3 py-2">
          <input
            className="ctl h-8 min-w-0 flex-1"
            placeholder="图片直链，回车确认"
            value={link}
            onChange={(e) => setLink(e.target.value)}
            onKeyDown={(e) => {
              const url = link.trim();
              if (e.key === 'Enter' && url) {
                onPick(url);
                onClose();
              }
            }}
          />
          <button
            type="button"
            className="row-act shrink-0 whitespace-nowrap"
            disabled={!link.trim()}
            onClick={() => {
              onPick(link.trim());
              onClose();
            }}
          >
            使用直链
          </button>
        </div>

        <div className="scroll-stable pane-body p-3">
          {list.length === 0 ? (
            <p className="empty">还没有上传过图片，点右上角「上传新图」</p>
          ) : (
            <div className="grid grid-cols-4 gap-2 xl:grid-cols-6">
              {list.map((f) => (
                <div key={f.url} className="group relative">
                  <button
                    type="button"
                    onClick={() => {
                      onPick(f.url);
                      onClose();
                    }}
                    className="flex w-full flex-col gap-1 rounded-control p-1 text-left transition-colors hover:bg-tile2"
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
                  <button
                    type="button"
                    aria-label="删除这张图片"
                    disabled={deleting === f.url}
                    onClick={() => void remove(f.url)}
                    className="absolute top-1.5 right-1.5 rounded-pill bg-ink/70 px-2 py-0.5 text-kicker text-fg opacity-0 transition-opacity group-hover:opacity-100 focus-visible:opacity-100 focus-visible:outline-none"
                  >
                    {deleting === f.url ? '…' : '删除'}
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>

        <input
          ref={fileRef}
          type="file"
          accept={ACCEPT.join(',')}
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

/** validate 返回错误文案；没问题返回空串。 */
function validate(file: File): string {
  if (!ACCEPT.includes(file.type)) return '只支持 JPG / PNG / GIF / WebP';
  if (file.size > MAX_BYTES) return `图片不能超过 ${Math.round(MAX_BYTES / 1024 / 1024)}MB`;
  return '';
}

/**
 * prepare 把图片压到最长边 1600 再上传。
 *
 * 运营常直接从手机截图或设计稿丢原图（4000px、8MB），
 * 后台列表只是缩略图，原图直传既慢又占空间。GIF 跳过压缩：canvas 会丢帧。
 */
async function prepare(file: File): Promise<File> {
  if (file.type === 'image/gif') return file;

  const bitmap = await createImageBitmap(file);
  if (bitmap.width < 32 || bitmap.height < 32) {
    bitmap.close();
    throw new Error('图片太小（至少 32×32）');
  }
  if (Math.max(bitmap.width, bitmap.height) > MAX_PIXELS) {
    bitmap.close();
    throw new Error('图片像素过大（最长边不能超过 10000）');
  }
  const scale = Math.min(1, MAX_EDGE / Math.max(bitmap.width, bitmap.height));
  if (scale >= 1 && file.size <= 2 * 1024 * 1024) {
    bitmap.close();
    return file;
  }

  const canvas = document.createElement('canvas');
  canvas.width = Math.round(bitmap.width * scale);
  canvas.height = Math.round(bitmap.height * scale);
  const ctx = canvas.getContext('2d');
  if (!ctx) {
    bitmap.close();
    return file;
  }
  ctx.drawImage(bitmap, 0, 0, canvas.width, canvas.height);
  bitmap.close();

  const type = file.type === 'image/png' ? 'image/png' : 'image/jpeg';
  const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, type, 0.85));
  if (!blob || blob.size >= file.size) return file;

  const name = file.name.replace(/\.[^.]+$/, type === 'image/png' ? '.png' : '.jpg');
  return new File([blob], name, { type });
}

