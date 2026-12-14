import { useEffect, useState } from 'react';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { ClockCounterClockwise, MagnifyingGlass, Trash, X } from '@phosphor-icons/react';
import { useSiteName, useStartup } from '@/shared/api/config';
import { vodKeys } from '@/shared/api/queryKeys';
import { fetchVodPage } from '@/shared/api/vod';
import { clearSearchHistory, readSearchHistory, recordSearchHistory } from '@/shared/lib/searchHistory';
import { PageHeader } from '@/shared/ui/PageHeader';
import { Pagination } from '@/shared/ui/Pagination';
import { PosterCard } from '@/shared/ui/PosterCard';
import { EmptyState, ErrorState, PosterGridSkeleton } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';

const PAGE_SIZE = 30;

export function SearchPage() {
  const search = useSearch({ strict: false }) as { wd?: string; page?: number };
  const navigate = useNavigate();
  const startup = useStartup();
  const siteName = useSiteName();

  const wd = (search.wd ?? '').trim();
  const page = search.page ?? 1;
  const [draft, setDraft] = useState(wd);
  const [history, setHistory] = useState<string[]>(readSearchHistory);
  const hotWords = startup.data?.search_hot ?? [];

  useEffect(() => {
    setDraft(wd);
    if (wd) setHistory(recordSearchHistory(wd));
  }, [wd]);

  useEffect(() => {
    document.title = wd ? `搜索「${wd}」 · ${siteName}` : `搜索 · ${siteName}`;
  }, [wd, siteName]);

  const query = useQuery({
    queryKey: vodKeys.list({ scope: 'search', wd, page, limit: PAGE_SIZE }),
    queryFn: ({ signal }) => fetchVodPage({ wd, page, limit: PAGE_SIZE }, signal),
    enabled: wd.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 60 * 1000,
    retry: 1,
  });

  const submit = (rawTerm: string) => {
    const clean = rawTerm.trim().slice(0, 60);
    if (clean) setHistory(recordSearchHistory(clean));
    void navigate({
      to: '/search',
      search: clean ? { wd: clean } : {},
    });
  };

  const goPage = (nextPage: number) => {
    void navigate({
      to: '/search',
      search: { wd, ...(nextPage > 1 ? { page: nextPage } : {}) },
    });
    window.scrollTo({ top: 0, behavior: 'smooth' });
  };

  const total = query.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const list = query.data?.list ?? [];
  const updating = Boolean(query.data) && query.isFetching && query.isPlaceholderData;

  return (
    <main className="screen-pad">
      <div className="page-shell">
        <PageHeader
          title="搜索影片"
          lead={wd ? `「${wd}」共找到 ${total} 个结果` : '输入片名、演员或关键词快速查找。'}
        />

        <form
          className="mt-6 flex max-w-2xl items-center gap-2 rounded-pill bg-surface px-4 py-2 shadow-[var(--sf-shadow-card)]"
          onSubmit={(event) => {
            event.preventDefault();
            submit(draft);
          }}
        >
          <MagnifyingGlass className="size-5 shrink-0 text-tertiary" aria-hidden />
          <input
            type="search"
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
            placeholder="搜索片名、演员或关键词"
            aria-label="全站搜索关键词"
            className="min-w-0 flex-1 bg-transparent py-1.5 text-body text-primary outline-none placeholder:text-tertiary"
          />
          {draft ? (
            <button
              type="button"
              aria-label="清空搜索词"
              onClick={() => {
                setDraft('');
                submit('');
              }}
              className="grid size-8 shrink-0 place-items-center rounded-pill text-tertiary transition-colors hover:bg-raised hover:text-primary"
            >
              <X className="size-4" aria-hidden />
            </button>
          ) : null}
          <button type="submit" className={buttonClass('primary', 'sm')}>
            搜索
          </button>
        </form>

        {!wd ? (
          <div className="mt-8 space-y-8">
            {history.length > 0 ? (
              <section>
                <div className="mb-3 flex items-center justify-between gap-3">
                  <h2 className="inline-flex items-center gap-2 text-kicker font-medium text-secondary">
                    <ClockCounterClockwise className="size-4" aria-hidden />
                    最近搜索
                  </h2>
                  <button
                    type="button"
                    onClick={() => setHistory(clearSearchHistory())}
                    className="inline-flex items-center gap-1 text-micro text-tertiary transition-colors hover:text-primary"
                  >
                    <Trash className="size-3.5" aria-hidden />
                    清空
                  </button>
                </div>
                <div className="flex flex-wrap gap-2">
                  {history.map((word) => (
                    <button
                      key={word}
                      type="button"
                      onClick={() => submit(word)}
                      className="sf-filter-chip"
                    >
                      {word}
                    </button>
                  ))}
                </div>
              </section>
            ) : null}

            {hotWords.length > 0 ? (
              <section>
                <h2 className="mb-3 text-kicker font-medium text-secondary">热门搜索</h2>
                <div className="flex flex-wrap gap-2">
                  {hotWords.map((word) => (
                    <button
                      key={word}
                      type="button"
                      onClick={() => submit(word)}
                      className="sf-filter-chip"
                    >
                      {word}
                    </button>
                  ))}
                </div>
              </section>
            ) : null}
          </div>
        ) : (
          <div className="mt-8">
            {query.isLoading && !query.data ? <PosterGridSkeleton count={18} /> : null}
            {query.isError ? (
              <ErrorState message="搜索请求失败" onRetry={() => void query.refetch()} />
            ) : null}
            {query.data && list.length === 0 ? (
              <EmptyState title={`未找到与「${wd}」相关的影片`} hint="试试更短的关键词，或使用右下角 AI 找片助手" />
            ) : null}
            {list.length > 0 ? (
              <>
                <div className={`sf-poster-grid transition-opacity duration-150${updating ? ' opacity-60' : ''}`}>
                  {list.map((vod) => (
                    <PosterCard key={vod.vod_id} vod={vod} className="w-full" />
                  ))}
                </div>
                <Pagination page={page} totalPages={totalPages} onChange={goPage} />
              </>
            ) : null}
          </div>
        )}
      </div>
    </main>
  );
}
