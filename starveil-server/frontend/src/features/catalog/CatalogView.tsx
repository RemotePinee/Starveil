import { useEffect } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { CaretLeft, CaretRight, ArrowCounterClockwise } from '@phosphor-icons/react';
import { vodKeys } from '@/shared/api/queryKeys';
import { PosterCard } from '@/shared/ui/PosterCard';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { AnimatedNumber } from '@/shared/ui/AnimatedNumber';
import { useDelayedLoading } from '@/shared/lib/useDelayedLoading';
import { useSlidingIndicator } from '@/shared/lib/useSlidingIndicator';
import { fetchCatalog, fetchVodTypes } from './api';
import { buildFilterRows, type FilterKind, type FilterRow } from './filters';
import type { CatalogSearch } from './searchParams';

const PAGE_SIZE = 42;

type Props = {
  search: CatalogSearch;
  selectedType: number;
  onSearch: (next: CatalogSearch) => void;
  onTypeChange: (next: number) => void;
};

function FilterRowView({ row, onPick }: { row: FilterRow; onPick: (kind: FilterKind, value: string) => void }) {
  return (
    <div className="sf-filter-row">
      <span className="sf-filter-label">{row.label}</span>
      <div className="sf-filter-options">
        {row.options.map((option) => (
          <button
            key={`${row.kind}-${option.value || 'all'}`}
            type="button"
            onClick={() => onPick(row.kind, option.value)}
            className={`sf-filter-chip${row.selected === option.value ? ' is-active' : ''}`}
          >
            {option.label}
          </button>
        ))}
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
    queryFn: ({ signal }) => fetchCatalog({ ...search, type: selectedType, page, limit: PAGE_SIZE }, signal),
    placeholderData: keepPreviousData,
    staleTime: 2 * 60 * 1000,
    retry: 1,
  });

  const loaded = Boolean(types.data && list.data);
  const showSkeleton = useDelayedLoading(!loaded && (types.isLoading || list.isLoading));
  const typeList = types.data?.list ?? [];
  const current = typeList.find((item) => item.type_id === selectedType);
  const rows = buildFilterRows(typeList, search, selectedType);
  const orderRow = rows.find((row) => row.kind === 'order');
  const filterRows = rows.filter((row) => row.kind !== 'order');
  const title = current?.type_name || '全部影片';
  const total = list.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const { containerRef: sortRef, indicatorRef: sortIndicatorRef } = useSlidingIndicator<HTMLDivElement>(
    loaded && orderRow ? orderRow.selected || 'latest' : null,
  );

  const selected = filterRows.flatMap((row) => {
    const option = row.options.find((item) => item.value === row.selected);
    if (!option || row.selected === '' || row.selected === '0') return [];
    return [{ key: `${row.kind}-${row.selected}`, label: option.label, kind: row.kind, value: row.selected }];
  });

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

  const clearAll = () => {
    if (selectedType > 0) {
      onTypeChange(0);
      return;
    }
    onSearch({ page: 1, by: search.by });
  };

  const goPage = (next: number) => {
    onSearch({ ...search, page: next });
    window.scrollTo({ top: 0, behavior: 'smooth' });
  };

  return (
    <main className="screen-pad">
      <div className="page-shell">
        <h1 className="sr-only">{title}</h1>

        {loaded ? (
        <section className="sf-filter" aria-label="筛选条件">
          {selected.length > 0 ? (
            <div className="sf-filter-row">
              <span className="sf-filter-label">已选</span>
              <div className="sf-filter-options items-center">
                {selected.map((item) => (
                  <button
                    key={item.key}
                    type="button"
                    className="sf-filter-chip is-active"
                    onClick={() => pick(item.kind, '')}
                  >
                    {item.label}
                  </button>
                ))}
                <button type="button" onClick={clearAll} className="ml-auto inline-flex items-center gap-1.5 text-kicker text-secondary hover:text-primary">
                  <ArrowCounterClockwise className="size-3.5" aria-hidden />
                  重置
                </button>
              </div>
            </div>
          ) : null}

          {filterRows.map((row) => (
            <FilterRowView key={row.kind} row={row} onPick={pick} />
          ))}
          {filterRows.length === 0 ? <p className="py-3 text-kicker text-tertiary">分类配置加载中。</p> : null}
        </section>
        ) : null}

        {loaded && orderRow ? (
          <div className="sf-filter-meta">
            <div />
            <div ref={sortRef} className="sf-sort is-sliding" role="tablist" aria-label="排序">
              <span ref={sortIndicatorRef} className="sf-sort-indicator" aria-hidden />
              {orderRow.options.map((option) => (
                <button
                  key={option.value || 'latest'}
                  type="button"
                  role="tab"
                  data-slide-key={option.value || 'latest'}
                  aria-selected={orderRow.selected === option.value}
                  className={orderRow.selected === option.value ? 'is-active' : ''}
                  onClick={() => pick('order', option.value)}
                >
                  按{option.label}
                </button>
              ))}
            </div>
            <div />
          </div>
        ) : null}

        {loaded ? (
        <div className="sf-result-bar">
          <span>
            共 <AnimatedNumber value={total} format={(n) => n.toLocaleString('zh-CN')} /> 个筛选结果
          </span>
          {totalPages > 1 ? (
            <div className="sf-result-pager">
              <span>
                <AnimatedNumber value={page} /> / {totalPages} 页
              </span>
              <button type="button" onClick={() => goPage(page - 1)} disabled={page <= 1} aria-label="上一页">
                <CaretLeft className="size-3.5" aria-hidden />
              </button>
              <button type="button" onClick={() => goPage(page + 1)} disabled={page >= totalPages} aria-label="下一页">
                <CaretRight className="size-3.5" aria-hidden />
              </button>
            </div>
          ) : null}
        </div>
        ) : null}

        {types.isError ? (
          <div className="mt-6">
            <ErrorState message="片库分类加载失败" onRetry={() => void types.refetch()} />
          </div>
        ) : null}
        {list.isError ? (
          <div className="mt-6">
            <ErrorState message="片库加载失败" onRetry={() => void list.refetch()} />
          </div>
        ) : null}

        {showSkeleton ? (
          <div className="sf-poster-grid" aria-hidden>
            {Array.from({ length: 14 }, (_, index) => (
              <div key={index}>
                <div className="aspect-2/3 animate-pulse rounded-poster bg-raised" />
                <div className="mt-2 h-3 w-3/4 animate-pulse rounded-pill bg-raised" />
              </div>
            ))}
          </div>
        ) : null}

        {loaded && list.data && list.data.list.length === 0 ? (
          <div className="mt-8">
            <EmptyState title="当前条件下没有影片" hint="清掉一两个筛选条件再试" />
          </div>
        ) : null}

        {loaded && list.data && list.data.list.length > 0 ? (
          <div className="sf-poster-grid">
            {list.data.list.map((vod) => (
              <PosterCard key={vod.vod_id} vod={vod} className="w-full" />
            ))}
          </div>
        ) : null}
      </div>
    </main>
  );
}
