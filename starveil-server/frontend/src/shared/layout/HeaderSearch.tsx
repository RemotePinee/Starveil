import { useEffect, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { ArrowUpRight, MagnifyingGlass, X } from '@phosphor-icons/react';
import { useStartup } from '@/shared/api/config';
import { api } from '@/shared/api/client';
import type { Page, VodItem } from '@/shared/api/types';

async function searchVods(term: string) {
  return api.get<Page<VodItem>>('v1.vod', { wd: term, page: 1, limit: 12 });
}

/**
 * 顶栏搜索：图标原地展开成输入框，结果浮在顶栏下方。
 * 不做独立搜索页，也不全屏遮挡当前内容。
 */
export function HeaderSearch() {
  const startup = useStartup();
  const hotWords = startup.data?.search_hot ?? [];
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState('');
  const [term, setTerm] = useState('');
  const rootRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open) return;
    inputRef.current?.focus();
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false);
    };
    const onPointer = (event: PointerEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false);
    };
    window.addEventListener('keydown', onKey);
    document.addEventListener('pointerdown', onPointer);
    return () => {
      window.removeEventListener('keydown', onKey);
      document.removeEventListener('pointerdown', onPointer);
    };
  }, [open]);

  useEffect(() => {
    const timer = window.setTimeout(() => setTerm(draft.trim()), 260);
    return () => window.clearTimeout(timer);
  }, [draft]);

  const results = useQuery({
    queryKey: ['header-search', term],
    queryFn: () => searchVods(term),
    enabled: open && term.length > 0,
    staleTime: 60 * 1000,
    retry: 1,
  });

  return (
    <div ref={rootRef} className={`header-search${open ? ' is-open' : ''}`}>
      <button
        type="button"
        aria-label={open ? '搜索' : '打开搜索'}
        className="header-search-icon"
        onClick={() => setOpen(true)}
      >
        <MagnifyingGlass className="size-5" aria-hidden />
      </button>
      <input
        ref={inputRef}
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
        onFocus={() => setOpen(true)}
        tabIndex={open ? 0 : -1}
        aria-label="搜索关键词"
        placeholder="搜索片名、演员或关键词"
        className="header-search-input"
      />
      {open ? (
        <button type="button" aria-label="关闭搜索" className="header-search-close" onClick={() => setOpen(false)}>
          <X className="size-4" aria-hidden />
        </button>
      ) : null}

      {open && !term && hotWords.length > 0 ? (
        <div className="header-search-panel">
          <p className="px-3 pb-2 pt-1 text-micro text-secondary">热门搜索</p>
          <div className="flex flex-wrap gap-2 px-3 pb-3">
            {hotWords.map((word) => (
              <button
                key={word}
                type="button"
                className="rounded-pill bg-raised px-3 py-1.5 text-micro text-secondary transition-colors hover:bg-overlay hover:text-primary"
                onClick={() => {
                  setDraft(word);
                  setTerm(word);
                }}
              >
                {word}
              </button>
            ))}
          </div>
        </div>
      ) : null}

      {open && term ? (
        <div className="header-search-panel">
          <div className="flex items-baseline justify-between gap-3 px-3 pb-2 pt-1">
            <p className="text-micro text-secondary">「{term}」</p>
            {results.data ? <span className="text-micro text-tertiary">{results.data.total} 个结果</span> : null}
          </div>
          {results.isLoading ? <div className="mx-3 h-20 animate-pulse rounded-card bg-raised" /> : null}
          {results.data && results.data.list.length === 0 ? (
            <p className="px-3 py-6 text-center text-kicker text-secondary">没有找到，换个关键词试试。</p>
          ) : null}
          <div className="max-h-96 overflow-y-auto">
            {(results.data?.list ?? []).map((vod) => (
              <Link
                key={vod.vod_id}
                to="/detail/$vodId"
                params={{ vodId: String(vod.vod_id) }}
                className="header-search-result"
                onClick={() => setOpen(false)}
              >
                <span className="header-search-thumb">
                  {vod.vod_pic ? <img src={vod.vod_pic} alt="" loading="lazy" /> : vod.vod_name.slice(0, 1)}
                </span>
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-kicker font-medium text-primary">{vod.vod_name}</span>
                  <span className="mt-0.5 block truncate text-micro text-tertiary">
                    {[vod.vod_year, vod.vod_area, vod.type_name].filter(Boolean).join(' · ')}
                  </span>
                </span>
                <ArrowUpRight className="size-3.5 shrink-0 text-tertiary" aria-hidden />
              </Link>
            ))}
          </div>
        </div>
      ) : null}
    </div>
  );
}
