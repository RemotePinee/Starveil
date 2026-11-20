import { useEffect } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { Funnel } from '@phosphor-icons/react';
import { vodKeys } from '@/shared/api/queryKeys';
import { PosterCard } from '@/shared/ui/PosterCard';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { cn } from '@/shared/lib/cn';
import { fetchCatalog, fetchVodTypes } from './api';
import { buildFilterRows, type FilterKind, type FilterRow } from './filters';
import type { CatalogSearch } from './searchParams';

const PAGE_SIZE = 24;

type Props = {
  search: CatalogSearch;
  selectedType: number;
  onSearch: (next: CatalogSearch) => void;
  onTypeChange: (next: number) => void;
};

function FilterRowView({
  row,
  onPick,
}: {
  row: FilterRow;
  onPick: (kind: FilterKind, value: string) => void;
}) {
  return (
    <div className="flex gap-4 border-t border-ink-700/50 py-3 first:border-t-0">
      <span className="w-10 shrink-0 pt-1.5 text-micro text-ink-500">{row.label}</span>
      <div className="no-scrollbar flex flex-1 gap-1.5 overflow-x-auto">
        {row.options.map((option) => {
          const active = row.selected === option.value;
          return (
            <button
              key={`${row.kind}-${option.value || 'all'}`}
              type="button"
              onClick={() => onPick(row.kind, option.value)}
              className={cn(
                'shrink-0 rounded-pill px-3 py-1.5 text-micro transition',
                active
                  ? 'bg-selected font-semibold text-on-selected'
                  : 'text-ink-300 hover:bg-ink-800 hover:text-ink-50',
              )}
            >
              {option.label}
            </button>
          );
        })}
      </div>
    </div>
  );
}

export function CatalogView({ search, selectedType, onSearch, onTypeChange }: Props) {
  const page = search.page ?? 1;
  const types = useQuery({
    queryKey: vodKeys.types(),
    queryFn: fetchVodTypes,
    staleTime: 10 * 60 * 1000,
    retry: 1,
  });
  const list = useQuery({
    queryKey: vodKeys.list({ ...search, type: selectedType, page, limit: PAGE_SIZE }),
    queryFn: ({ signal }) =>
      fetchCatalog({ ...search, type: selectedType, page, limit: PAGE_SIZE }, signal),
    placeholderData: keepPreviousData,
    staleTime: 2 * 60 * 1000,
    retry: 1,
  });

  const typeList = types.data?.list ?? [];
  const current = typeList.find((item) => item.type_id === selectedType);
  const rows = buildFilterRows(typeList, search, selectedType);
  const title = current?.type_name || (selectedType > 0 ? '片库' : '全部影片');
  const total = list.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));

  useEffect(() => {
    document.title = `${title} · Starveil`;
  }, [title]);

  const pick = (kind: FilterKind, value: string) => {
    if (kind === 'type' || kind === 'subtype') {
      onTypeChange(Number(value) || 0);
      return;
    }
    if (kind === 'order') {
      onSearch({ ...search, by: (value || undefined) as CatalogSearch['by'], page: 1 });
      return;
    }
    const key = kind === 'class' ? 'class' : kind;
    onSearch({ ...search, [key]: value || undefined, page: 1 });
  };

  const goPage = (next: number) => {
    onSearch({ ...search, page: next });
    window.scrollTo({ top: 0, behavior: 'smooth' });
  };

  return (
    <main className="mx-auto w-full max-w-7xl px-page pb-20 pt-28">
      <header className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="inline-flex items-center gap-2 text-kicker tracking-[0.18em] text-aqua">
            <Funnel className="size-4" aria-hidden />
            LIBRARY
          </p>
          <h1 className="mt-2 text-3xl font-semibold tracking-tight text-ink-50 md:text-4xl">{title}</h1>
          <p className="mt-2 text-kicker text-ink-300">按分类、地区、年份与语言收窄，直到找到今晚那一部。</p>
        </div>
        {list.data ? <p className="text-kicker text-ink-300">共 {total} 部</p> : null}
      </header>

      <section className="mt-7 rounded-card border border-ink-700 bg-ink-900/50 px-4 py-1 md:px-6" aria-label="筛选条件">
        {rows.map((row) => (
          <FilterRowView key={row.kind} row={row} onPick={pick} />
        ))}
        {rows.length <= 1 ? (
          <p className="border-t border-ink-700/50 py-3 text-micro text-ink-500">分类配置加载中，先按默认顺序浏览。</p>
        ) : null}
      </section>

      {list.isError ? (
        <div className="mt-8">
          <ErrorState message="片库加载失败" onRetry={() => void list.refetch()} />
        </div>
      ) : null}

      {list.isLoading ? (
        <div className="mt-8 grid grid-cols-2 gap-gutter sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
          {Array.from({ length: 12 }, (_, index) => (
            <div key={index}>
              <div className="aspect-2/3 animate-pulse rounded-poster bg-ink-800" />
              <div className="mt-2 h-3 w-3/4 animate-pulse rounded-pill bg-ink-800" />
            </div>
          ))}
        </div>
      ) : null}

      {list.data && list.data.list.length === 0 ? (
        <div className="mt-8">
          <EmptyState title="当前条件下没有影片" hint="清掉一两个筛选条件再试" />
        </div>
      ) : null}

      {list.data && list.data.list.length > 0 ? (
        <>
          <div className="mt-8 grid grid-cols-2 gap-gutter sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
            {list.data.list.map((vod) => (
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
