import { useEffect } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { CaretLeft, CaretRight, ArrowCounterClockwise, X } from '@phosphor-icons/react';
import { useSiteName } from '@/shared/api/config';
import { vodKeys } from '@/shared/api/queryKeys';
import { PosterCard } from '@/shared/ui/PosterCard';
import { EmptyState, ErrorState, PosterGridSkeleton } from '@/shared/ui/States';
import { AnimatedNumber } from '@/shared/ui/AnimatedNumber';
import { useSlidingIndicator } from '@/shared/lib/useSlidingIndicator';
import { fetchCatalog, fetchVodTypes } from './api';
import { FilterRowView } from './FilterRowView';
import { buildFilterRows, type FilterKind } from './filters';
import type { CatalogSearch } from './searchParams';

const PAGE_SIZE = 42;
const SKELETON_CHIPS = [44, 56, 56, 68, 56, 72, 64, 52];

type Props = {
  search: CatalogSearch;
  selectedType: number;
  onSearch: (next: CatalogSearch) => void;
  onTypeChange: (next: number) => void;
};

type ActiveChip = {
  key: string;
  label: string;
  onClear: () => void;
};

function CatalogSkeleton() {
  return (
    <div className="sf-skeleton-delay" aria-hidden>
      <section className="sf-filter">
        {['频道', '类型', '地区', '年份', '语言'].map((label, row) => (
          <div className="sf-filter-row" key={label}>
            <span className="sf-filter-label">
              <span className="sf-skeleton block h-3.5 w-8 rounded-pill" />
            </span>
            <div className="sf-filter-options">
              {SKELETON_CHIPS.map((width, chip) => (
                <span
                  key={chip}
                  className={`sf-filter-chip sf-skeleton ${width > 64 ? 'w-20' : width > 52 ? 'w-16' : 'w-12'}`}
                  data-row={row}
                />
              ))}
            </div>
          </div>
        ))}
      </section>
      <div className="sf-filter-meta">
        <div />
        <div className="sf-sort">
          {[0, 1, 2].map((idx) => (
            <span key={idx} className="sf-skeleton mx-0.5 block h-9 w-31 rounded-card" />
          ))}
        </div>
        <div />
      </div>
      <div className="sf-result-bar">
        <span className="sf-skeleton h-4 w-36 rounded-pill" />
        <span className="sf-skeleton h-7 w-28 rounded-pill" />
      </div>
      <PosterGridSkeleton count={21} />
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
  const typeList = types.data?.list ?? [];
  const current = typeList.find((item) => item.type_id === selectedType);
  const rootSelected = current ? (current.type_pid > 0 ? current.type_pid : current.type_id) : 0;
  const rows = buildFilterRows(typeList, search, selectedType);
  const orderRow = rows.find((row) => row.kind === 'order');
  const filterRows = rows.filter((row) => row.kind !== 'order');
  const title = current?.type_name || '全部影片';
  const total = list.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const updating = loaded && list.isFetching && list.isPlaceholderData;
  const { containerRef: sortRef, indicatorRef: sortIndicatorRef } = useSlidingIndicator<HTMLDivElement>(
    loaded && orderRow ? orderRow.selected || 'latest' : null,
  );

  const activeChips: ActiveChip[] = [];
  if (rootSelected > 0) {
    const rootItem = typeList.find((item) => item.type_id === rootSelected);
    if (rootItem) {
      activeChips.push({ key: 'type', label: rootItem.type_name, onClear: () => onTypeChange(0) });
    }
  }
  if (selectedType > 0 && current && current.type_pid > 0) {
    activeChips.push({
      key: 'subtype',
      label: current.type_name,
      onClear: () => onTypeChange(rootSelected),
    });
  }
  if (search.class) {
    activeChips.push({
      key: 'class',
      label: search.class,
      onClear: () => onSearch({ ...search, class: undefined, page: 1 }),
    });
  }
  for (const [key, label] of [
    ['area', search.area],
    ['year', search.year],
    ['lang', search.lang],
  ] as const) {
    if (!label) continue;
    activeChips.push({
      key,
      label,
      onClear: () => onSearch({ ...search, [key]: undefined, page: 1 }),
    });
  }

  const siteName = useSiteName();

  useEffect(() => {
    document.title = `${title} · ${siteName}`;
  }, [title, siteName]);

  const pick = (kind: FilterKind, value: string) => {
    if (kind === 'type') {
      onTypeChange(Number(value) || 0);
      return;
    }
    if (kind === 'subtype') {
      if (value.startsWith('class:')) {
        const nextClass = value.slice(6);
        onSearch({ ...search, class: search.class === nextClass ? undefined : nextClass, page: 1 });
        return;
      }
      onTypeChange(Number(value) || 0);
      return;
    }
    if (kind === 'order') {
      onSearch({ ...search, by: (value || undefined) as CatalogSearch['by'], page: 1 });
      return;
    }
    const currentVal = search[kind as 'area' | 'year' | 'lang'] ?? '';
    const nextVal = value && currentVal === value ? '' : value;
    onSearch({ ...search, [kind]: nextVal || undefined, page: 1 });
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

        {!loaded && (types.isLoading || list.isLoading) ? <CatalogSkeleton /> : null}

        {loaded ? (
          <>
            <section className="sf-filter" aria-label="筛选条件">
              {filterRows.map((row) => (
                <FilterRowView key={row.kind} row={row} onPick={pick} />
              ))}
              {filterRows.length === 0 ? <p className="py-3 text-kicker text-tertiary">分类配置加载中。</p> : null}
            </section>

            {orderRow ? (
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

            <div className="sf-result-bar">
              <div className="sf-result-summary">
                <span className="sf-result-count">
                  共 <AnimatedNumber value={total} format={(n) => n.toLocaleString('zh-CN')} /> 个筛选结果
                </span>
                {activeChips.length > 0 ? (
                  <div className="sf-active-tags" aria-label="已选筛选条件">
                    {activeChips.map((chip) => (
                      <button
                        key={chip.key}
                        type="button"
                        onClick={chip.onClear}
                        className="sf-active-tag"
                        aria-label={`移除 ${chip.label}`}
                      >
                        <span>{chip.label}</span>
                        <X className="size-3 text-tertiary" aria-hidden />
                      </button>
                    ))}
                    <button type="button" onClick={clearAll} className="sf-reset-btn">
                      <ArrowCounterClockwise className="size-3.5" aria-hidden />
                      重置
                    </button>
                  </div>
                ) : null}
                {updating ? <span className="shrink-0 text-kicker text-tertiary">更新中…</span> : null}
              </div>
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
          </>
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

        {loaded && list.data && list.data.list.length === 0 ? (
          <div className="mt-8">
            <EmptyState title="当前条件下没有影片" hint="清掉一两个筛选条件再试" />
          </div>
        ) : null}

        {loaded && list.data && list.data.list.length > 0 ? (
          <div className={`sf-poster-grid transition-opacity duration-150${updating ? ' opacity-60' : ''}`}>
            {list.data.list.map((vod) => (
              <PosterCard key={vod.vod_id} vod={vod} className="w-full" />
            ))}
          </div>
        ) : null}
      </div>
    </main>
  );
}
