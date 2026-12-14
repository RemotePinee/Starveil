import { useEffect, useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link, useNavigate } from '@tanstack/react-router';
import { ArrowUpRight, ClockCounterClockwise, MagnifyingGlass, Trash, X } from '@phosphor-icons/react';
import { useStartup } from '@/shared/api/config';
import { fetchVodPage } from '@/shared/api/vod';
import { clearSearchHistory, readSearchHistory, recordSearchHistory } from '@/shared/lib/searchHistory';

/**
 * 顶栏搜索：图标原地展开成输入框，结果浮在顶栏下方；
 * 支持 `/` 或 `Ctrl/Cmd+K` 全局唤起、上下键选择、回车直达全部结果页与最近搜索记录。
 */
export function HeaderSearch() {
  const startup = useStartup();
  const navigate = useNavigate();
  const hotWords = startup.data?.search_hot ?? [];
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState('');
  const [term, setTerm] = useState('');
  const [activeIndex, setActiveIndex] = useState(-1);
  const [history, setHistory] = useState<string[]>(readSearchHistory);
  const rootRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  // 全局快捷键：`/` 或 `Ctrl/Cmd + K` 快速聚焦搜索框。
  useEffect(() => {
    const onGlobalKey = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement | null;
      const inEditable = Boolean(target?.closest('input, textarea, select, [contenteditable="true"]'));
      if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
        event.preventDefault();
        setOpen(true);
        return;
      }
      if (event.key === '/' && !event.metaKey && !event.ctrlKey && !event.altKey && !inEditable) {
        event.preventDefault();
        setOpen(true);
      }
    };
    window.addEventListener('keydown', onGlobalKey);
    return () => window.removeEventListener('keydown', onGlobalKey);
  }, []);

  useEffect(() => {
    if (!open) return;
    setHistory(readSearchHistory());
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
    const timer = window.setTimeout(() => setTerm(draft.trim()), 240);
    return () => window.clearTimeout(timer);
  }, [draft]);

  const results = useQuery({
    queryKey: ['header-search', term],
    queryFn: ({ signal }) => fetchVodPage({ wd: term, page: 1, limit: 12 }, signal),
    enabled: open && term.length > 0,
    staleTime: 60 * 1000,
    retry: 1,
  });

  const items = results.data?.list ?? [];

  useEffect(() => {
    setActiveIndex(-1);
  }, [term, items.length]);

  const goSearchPage = (word: string) => {
    const clean = word.trim();
    if (!clean) return;
    setHistory(recordSearchHistory(clean));
    setOpen(false);
    void navigate({ to: '/search', search: { wd: clean } });
  };

  const handleInputKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'ArrowDown' && items.length > 0) {
      event.preventDefault();
      setActiveIndex((prev) => (prev + 1) % items.length);
      return;
    }
    if (event.key === 'ArrowUp' && items.length > 0) {
      event.preventDefault();
      setActiveIndex((prev) => (prev <= 0 ? items.length - 1 : prev - 1));
      return;
    }
    if (event.key === 'Enter') {
      event.preventDefault();
      const picked = activeIndex >= 0 ? items[activeIndex] : undefined;
      if (picked) {
        setHistory(recordSearchHistory(term || draft));
        setOpen(false);
        void navigate({ to: '/detail/$vodId', params: { vodId: String(picked.vod_id) } });
      } else if (draft.trim()) {
        goSearchPage(draft);
      }
    }
  };

  const showSuggestions = open && !term && (history.length > 0 || hotWords.length > 0);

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
        onKeyDown={handleInputKeyDown}
        tabIndex={open ? 0 : -1}
        aria-label="搜索关键词"
        placeholder="搜索片名、演员（快捷键 /）"
        className="header-search-input"
      />
      {open ? (
        <button type="button" aria-label="关闭搜索" className="header-search-close" onClick={() => setOpen(false)}>
          <X className="size-4" aria-hidden />
        </button>
      ) : null}

      {showSuggestions ? (
        <div className="header-search-panel">
          {history.length > 0 ? (
            <div className="pb-2">
              <div className="flex items-center justify-between px-3 pb-2 pt-1">
                <p className="inline-flex items-center gap-1.5 text-micro text-secondary">
                  <ClockCounterClockwise className="size-3.5" aria-hidden />
                  最近搜索
                </p>
                <button
                  type="button"
                  onClick={() => setHistory(clearSearchHistory())}
                  className="inline-flex items-center gap-1 text-micro text-tertiary transition-colors hover:text-primary"
                >
                  <Trash className="size-3" aria-hidden />
                  清空
                </button>
              </div>
              <div className="flex flex-wrap gap-2 px-3">
                {history.map((word) => (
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

          {hotWords.length > 0 ? (
            <div>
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
        </div>
      ) : null}

      {open && term ? (
        <div className="header-search-panel">
          <div className="flex items-baseline justify-between gap-3 px-3 pb-2 pt-1">
            <p className="text-micro text-secondary">「{term}」</p>
            {results.data ? <span className="text-micro text-tertiary">{results.data.total} 个结果</span> : null}
          </div>
          {results.isLoading ? <div className="mx-3 mb-3 h-20 animate-pulse rounded-card bg-raised" /> : null}
          {results.isError ? (
            <div className="flex items-center justify-between gap-3 px-3 py-4 text-micro text-secondary">
              <span>搜索失败，请稍后重试</span>
              <button
                type="button"
                onClick={() => void results.refetch()}
                className="rounded-pill bg-raised px-3 py-1 text-primary transition-colors hover:bg-overlay"
              >
                重试
              </button>
            </div>
          ) : null}
          {results.data && items.length === 0 ? (
            <p className="px-3 py-6 text-center text-kicker text-secondary">没有找到，换个关键词试试。</p>
          ) : null}
          <div className="max-h-96 overflow-y-auto" role="listbox" aria-label="搜索结果">
            {items.map((vod, index) => (
              <Link
                key={vod.vod_id}
                to="/detail/$vodId"
                params={{ vodId: String(vod.vod_id) }}
                role="option"
                aria-selected={index === activeIndex}
                className={`header-search-result${index === activeIndex ? ' bg-raised' : ''}`}
                onMouseEnter={() => setActiveIndex(index)}
                onClick={() => {
                  setHistory(recordSearchHistory(term));
                  setOpen(false);
                }}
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
          {results.data && results.data.total > 0 ? (
            <div className="border-t border-divider px-3 py-2">
              <button
                type="button"
                onClick={() => goSearchPage(term)}
                className="flex w-full items-center justify-between rounded-control px-2 py-1.5 text-micro font-medium text-secondary transition-colors hover:bg-raised hover:text-primary"
              >
                <span>查看全部 {results.data.total} 个结果</span>
                <ArrowUpRight className="size-3.5" aria-hidden />
              </button>
            </div>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}
