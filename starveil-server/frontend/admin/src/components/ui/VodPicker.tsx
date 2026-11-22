/**
 * VodPicker：选片弹层。
 *
 * 后台所有「手填影片 id」的地方都用它。手填的流程是先跑片库查片、记 id、再回来粘，
 * 运营一天要点几十次，这是后台最烦的一步。
 *
 * 数据走既有 `vods` 接口：有关键词按词搜，没关键词按热度给一页——不搜也能翻。
 * 点一项直接回调，调用方负责合并去重与落库。
 */
import { useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { api } from '@/lib/api';

type PickVod = { vod_id: number; vod_name: string; vod_pic?: string };

const PAGE = 24;

export function VodPicker({
  open,
  onClose,
  onPick,
  picked = [],
}: {
  open: boolean;
  onClose: () => void;
  onPick: (vod: PickVod) => void;
  /** 已在列表里的 id：标灰、不可再点，避免重复添加。 */
  picked?: number[];
}) {
  const [keyword, setKeyword] = useState('');
  const [list, setList] = useState<PickVod[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const inputRef = useRef<HTMLInputElement>(null);

  const search = async (kw: string) => {
    setLoading(true);
    setError('');
    try {
      const query = `vods?limit=${PAGE}${kw ? `&wd=${encodeURIComponent(kw)}` : ''}`;
      const res = await api.get<{ list: PickVod[] }>(query);
      setList(res.list ?? []);
    } catch {
      setError('读取片库失败，请重试');
    } finally {
      setLoading(false);
    }
  };

  // 每次打开都从空关键词重来：上次搜的词留着会让下次进来看到一堆不相关的结果
  useEffect(() => {
    if (!open) return;
    setKeyword('');
    void search('');
    inputRef.current?.focus();
  }, [open]);

  // 弹层的键盘约定只有 Esc 关闭；焦点陷阱交给浏览器（浏览器对 role=dialog 已有约束）
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, [open, onClose]);

  if (!open) return null;

  return createPortal(
    <div className="fixed inset-0 z-50 flex items-center justify-center p-6" role="dialog" aria-modal="true">
      <button type="button" aria-label="关闭" className="absolute inset-0 bg-ink/70" onClick={onClose} />
      <div className="relative z-10 flex max-h-[82vh] w-full max-w-3xl flex-col overflow-hidden rounded-card bg-tile shadow-pop">
        <div className="flex items-center gap-2 border-b border-soft px-4 py-3">
          <b className="shrink-0 whitespace-nowrap text-sm font-semibold text-fg">从片库选片</b>
          {/* .ctl 自带 width:100%，在 flex 行里会把两个按钮挤成竖排；min-w-0 + flex-1 才是「占满剩余」 */}
          <input
            ref={inputRef}
            className="ctl ml-2 h-8 min-w-0 flex-1"
            placeholder="搜片名，回车搜索"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter') void search(keyword.trim());
            }}
          />
          <button type="button" className="row-act shrink-0 whitespace-nowrap" disabled={loading} onClick={() => void search(keyword.trim())}>
            搜索
          </button>
          <button type="button" className="row-act shrink-0 whitespace-nowrap" onClick={onClose}>关闭</button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto p-4">
          {error ? <p className="empty">{error}</p> : null}
          {!error && loading ? <p className="empty">加载中…</p> : null}
          {!error && !loading && list.length === 0 ? <p className="empty">没搜到片子，换个词试试</p> : null}
          {!error && !loading && list.length > 0 ? (
            <div className="grid grid-cols-6 gap-3">
              {list.map((v) => {
                const used = picked.includes(v.vod_id);
                return (
                  <button
                    key={v.vod_id}
                    type="button"
                    disabled={used}
                    onClick={() => onPick(v)}
                    title={`${v.vod_name}${used ? '（已加入）' : ''}`}
                    className={`group text-left ${used ? 'cursor-not-allowed opacity-35' : ''}`}
                  >
                    {/* 缺图就给一块底色，不要在这里画品牌占位——后台只需要看得出这里有一格 */}
                    <span className="relative block aspect-2/3 overflow-hidden rounded-poster bg-raised">
                      {v.vod_pic ? (
                        <img src={v.vod_pic} alt="" loading="lazy" className="size-full object-cover" />
                      ) : null}
                    </span>
                    <span className="mt-1 block truncate text-kicker text-fg2">{v.vod_name}</span>
                  </button>
                );
              })}
            </div>
          ) : null}
        </div>

        <div className="border-t border-soft px-4 py-2 text-kicker text-fg3">
          点封面即加入；已加入的会置灰。不搜也能翻当前热门的 {PAGE} 部。
        </div>
      </div>
    </div>,
    document.body,
  );
}
