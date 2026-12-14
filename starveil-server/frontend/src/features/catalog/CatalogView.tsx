import { useEffect } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { CaretLeft, CaretRight, ArrowCounterClockwise, X } from '@phosphor-icons/react';
import { useSiteName } from '@/shared/api/config';
import { vodKeys } from '@/shared/api/queryKeys';
import { PosterCard } from '@/shared/ui/PosterCard';
import { Pagination } from '@/shared/ui/Pagination';
import { EmptyState, ErrorState, PosterGridSkeleton } from '@/shared/ui/States';
import { AnimatedNumber } from '@/shared/ui/AnimatedNumber';
import { useSlidingIndicator } from '@/shared/lib/useSlidingIndicator';
import { useProgressiveCount } from '@/shared/lib/useProgressiveCount';
import { fetchCatalog, fetchVodTypes } from './api';
import { FilterRowView } from './FilterRowView';
import { buildFilterRows, type FilterKind } from './filters';
import type { CatalogSearch } from './searchParams';

const PAGE_SIZE = 42;

/**
 * 骨架屏各行差异化宽度分布：保留真实 5 行筛选结构，避免每行完全一致的僵硬砖墙感。
 * 静态文案（频道/类型/地区/年份/语言、按最新/按最热/按评分）直接落位，不打成灰块。
 */
const FILTER_SKELETON_ROWS: ReadonlyArray<{ label: string; widths: readonly string[]; hint?: boolean }> = [
  { label: '频道', widths: ['w-14', 'w-14', 'w-14', 'w-14', 'w-20', 'w-18', 'w-22', 'w-18'] },
  { label: '类型', widths: ['w-14'], hint: true },
  { label: '地区', widths: ['w-14', 'w-14', 'w-20', 'w-14', 'w-14', 'w-20', 'w-14', 'w-18', 'w-14', 'w-20', 'w-14'] },
  { label: '年份', widths: ['w-14', 'w-16', 'w-16', 'w-16', 'w-16', 'w-16', 'w-16', 'w-16', 'w-16', 'w-16', 'w-16'] },
  { label: '语言', widths: ['w-14', 'w-14', 'w-24', 'w-14', 'w-14', 'w-14', 'w-14', 'w-20', 'w-14', 'w-20'] },
];

const SORT_LABELS = ['按最新', '按最热', '按评分'] as const;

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

function FilterRowsSkeleton() {
  return (
    <section className="sf-filter sf-skeleton-delay" aria-hidden>
      {FILTER_SKELETON_ROWS.map((row, rowIndex) => (
        <div className="sf-filter-row" key={row.label}>
          <span className="sf-filter-label opacity-55">{row.label}</span>
          <div className={`sf-filter-options${row.hint ? '' : ' sf-skeleton-fade-r'}`}>
            {row.widths.map((widthClass, chipIndex) => (
              <span
                key={chipIndex}
                style={{ '--skel-i': rowIndex + chipIndex } as React.CSSProperties}
                className={`sf-skeleton h-9 shrink-0 rounded-control ${widthClass}${
                  chipIndex === 0 ? ' opacity-95' : ' opacity-60'
                }`}
              />
            ))}
            {row.hint ? (
              <span
                style={{ '--skel-i': rowIndex + 2 } as React.CSSProperties}
                className="sf-skeleton ml-1 h-3 w-40 shrink-0 rounded-pill opacity-45"
              />
            ) : null}
          </div>
        </div>
      ))}
    </section>
  );
}

function CatalogSortAndBarSkeleton() {
  return (
    <div className="sf-skeleton-delay" aria-hidden>
      <div className="sf-filter-meta">
        <div />
        <div className="sf-sort opacity-70">
          {SORT_LABELS.map((label, idx) => (
            <span
              key={label}
              className={`inline-flex h-9 min-w-31 items-center justify-center rounded-control text-body ${
                idx === 0 ? 'bg-raised/80 text-secondary' : 'text-tertiary'
              }`}
            >
              {label}
            </span>
          ))}
        </div>
        <div />
      </div>
      <div className="sf-result-bar">
        <span className="sf-skeleton h-4 w-36 rounded-pill opacity-70" />
        <div className="sf-result-pager opacity-60">
          <span className="sf-skeleton h-3.5 w-14 rounded-pill" />
          <span className="sf-skeleton size-7 rounded-pill" />
          <span className="sf-skeleton size-7 rounded-pill" />
        </div>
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

  const typesReady = Boolean(types.data);
  const listReady = Boolean(list.data);
  const loaded = typesReady && listReady;
  const typeList = types.data?.list ?? [];
  const current = typeList.find((item) => item.type_id === selectedType);
  const rootSelected = current ? (current.type_pid > 0 ? current.type_pid : current.type_id) : 0;
  const rows = buildFilterRows(typeList, search, selectedType);
  const orderRow = rows.find((row) => row.kind === 'order');
  const filterRows = rows.filter((row) => row.kind !== 'order');
  const title = current?.type_name || '全部影片';
  const total = list.data?.total ?? 0;
  const totalPages = Math.max(1, Math.ceil(total / PAGE_SIZE));
  const listItems = list.data?.list ?? [];
  const visibleCount = useProgressiveCount(listItems.length, 21);
  const updating = listReady && list.isFetching && list.isPlaceholderData;
  const { containerRef: sortRef, indicatorRef: sortIndicatorRef } = useSlidingIndicator<HTMLDivElement>(
    typesReady && orderRow ? orderRow.selected || 'latest' : null,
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

        {!typesReady && types.isLoading ? <FilterRowsSkeleton /> : null}

        {typesReady ? (
          <section className="sf-filter" aria-label="筛选条件">
            {filterRows.map((row) => (
              <FilterRowView key={row.kind} row={row} onPick={pick} />
            ))}
            {filterRows.length === 0 ? <p className="py-3 text-kicker text-tertiary">分类配置加载中。</p> : null}
          </section>
        ) : null}

        {!loaded && (types.isLoading || list.isLoading) ? (
          <>
            {!typesReady ? <CatalogSortAndBarSkeleton /> : (
              <>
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
                <div className="sf-result-bar sf-skeleton-delay" aria-hidden>
                  <span className="sf-skeleton h-4 w-36 rounded-pill opacity-70" />
                  <div className="sf-result-pager opacity-60">
                    <span className="sf-skeleton h-3.5 w-14 rounded-pill" />
                    <span className="sf-skeleton size-7 rounded-pill" />
                    <span className="sf-skeleton size-7 rounded-pill" />
                  </div>
                </div>
              </>
            )}
            <PosterGridSkeleton count={21} />
          </>
        ) : null}

        {loaded ? (
          <>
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
          <>
            <div className={`sf-poster-grid transition-opacity duration-150${updating ? ' opacity-60' : ''}`}>
              {listItems.slice(0, visibleCount).map((vod, index) => (
                <PosterCard key={vod.vod_id} vod={vod} priority={index < 14} className="w-full" />
              ))}
            </div>
            <Pagination page={page} totalPages={totalPages} onChange={goPage} />
          </>
        ) : null}
      </div>
    </main>
  );
}
