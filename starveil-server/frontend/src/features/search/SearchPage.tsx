import { useEffect, useState } from 'react';
import { useNavigate, useSearch } from '@tanstack/react-router';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { MagnifyingGlass } from '@phosphor-icons/react';
import { useStartup } from '@/shared/api/config';
import { vodKeys } from '@/shared/api/queryKeys';
import { PosterCard } from '@/shared/ui/PosterCard';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { fetchVodPage } from './api';

const PAGE_SIZE = 24;

export function SearchPage() {
  const search = useSearch({ from: '/search' });
  const wd = search.wd ?? '';
  const page = search.page ?? 1;
  const navigate = useNavigate();
  const startup = useStartup();
  const [draft, setDraft] = useState(wd);

  useEffect(() => setDraft(wd), [wd]);

  const result = useQuery({
    queryKey: vodKeys.list({ wd, page, limit: PAGE_SIZE }),
    queryFn: ({ signal }) => fetchVodPage({ wd, page, limit: PAGE_SIZE }, signal),
    enabled: wd.length > 0,
    placeholderData: keepPreviousData,
    staleTime: 2 * 60 * 1000,
    retry: 1,
  });

  useEffect(() => {
    document.title = wd ? `搜索「${wd}」· Starveil` : '搜索 · Starveil';
  }, [wd]);

  const submit = (value: string) => {
    const next = value.trim();
    if (!next) return;
    void navigate({ to: '/search', search: { wd: next, page: 1 } });
  };

  const goPage = (next: number) => {
    void navigate({ to: '/search', search: { wd, page: next } });
    window.scrollTo({ top: 0, behavior: 'smooth' });
  };

  const total = result.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  return (
    <main className="mx-auto w-full max-w-7xl px-page pb-20 pt-28">
      <header className="max-w-3xl">
        <p className="text-kicker tracking-[0.18em] text-aqua">SEARCH</p>
        <h1 className="mt-2 text-3xl font-semibold tracking-tight text-ink-50 md:text-4xl">
          {wd ? `「${wd}」的结果` : '搜一部想看的'}
        </h1>
        <form
          className="mt-6 flex items-center gap-2 rounded-pill border border-ink-600 bg-ink-900 px-4 py-2 focus-within:border-aqua"
          onSubmit={(event) => {
            event.preventDefault();
            submit(draft);
          }}
        >
          <MagnifyingGlass className="size-5 shrink-0 text-ink-300" aria-hidden />
          <input
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
            placeholder="片名、演员、关键词"
            aria-label="搜索关键词"
            className="min-w-0 flex-1 bg-transparent py-2 text-body text-ink-50 placeholder:text-ink-500 focus:outline-none"
          />
          <button
            type="submit"
            className="shrink-0 rounded-pill bg-aqua px-4 py-2 text-kicker font-semibold text-void transition hover:bg-aqua-soft"
          >
            搜索
          </button>
        </form>
      </header>

      {!wd ? (
        <section className="mt-10">
          <h2 className="text-title font-semibold text-ink-50">大家都在搜</h2>
          <div className="mt-4 flex flex-wrap gap-2">
            {(startup.data?.search_hot ?? []).map((keyword) => (
              <button
                key={keyword}
                type="button"
                onClick={() => submit(keyword)}
                className="rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-100 transition hover:border-aqua hover:text-aqua"
              >
                {keyword}
              </button>
            ))}
            {(startup.data?.search_hot?.length ?? 0) === 0 ? (
              <p className="text-kicker text-ink-300">输入片名开始搜索。</p>
            ) : null}
          </div>
        </section>
      ) : null}

      {wd && result.isError ? (
        <div className="mt-8">
          <ErrorState message="搜索失败，请检查网络后重试" onRetry={() => void result.refetch()} />
        </div>
      ) : null}

      {wd && result.isLoading ? (
        <div className="mt-8 grid grid-cols-2 gap-gutter sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
          {Array.from({ length: 12 }, (_, index) => (
            <div key={index}>
              <div className="aspect-2/3 animate-pulse rounded-poster bg-ink-800" />
              <div className="mt-2 h-3 w-3/4 animate-pulse rounded-pill bg-ink-800" />
            </div>
          ))}
        </div>
      ) : null}

      {wd && result.data && result.data.list.length === 0 ? (
        <div className="mt-8">
          <EmptyState title={`没有找到「${wd}」`} hint="换个关键词，或者去榜单逛逛" />
        </div>
      ) : null}

      {wd && result.data && result.data.list.length > 0 ? (
        <>
          <p className="mt-8 text-kicker text-ink-300">共 {total} 部</p>
          <div className="mt-4 grid grid-cols-2 gap-gutter sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
            {result.data.list.map((vod) => (
              <PosterCard key={vod.vod_id} vod={vod} className="w-full md:w-full" />
            ))}
          </div>
          {totalPages > 1 ? (
            <nav className="mt-10 flex items-center justify-center gap-3" aria-label="分页">
              <button
                type="button"
                disabled={page <= 1}
                onClick={() => goPage(page - 1)}
                className="rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-100 transition enabled:hover:border-aqua disabled:opacity-40"
              >
                上一页
              </button>
              <span className="text-kicker text-ink-300">
                {page} / {totalPages}
              </span>
              <button
                type="button"
                disabled={page >= totalPages}
                onClick={() => goPage(page + 1)}
                className="rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-100 transition enabled:hover:border-aqua disabled:opacity-40"
              >
                下一页
              </button>
            </nav>
          ) : null}
        </>
      ) : null}
    </main>
  );
}
