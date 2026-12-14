import { useEffect, useRef, useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { PlayURL } from '@/shared/api/types';
import { useSlidingIndicator } from '@/shared/lib/useSlidingIndicator';
import '@/shared/styles/cinema-watch.css';

const PAGE_SIZE = 50;

type Props = {
  vodId: number;
  sid: number;
  urls: PlayURL[];
  /** 当前正在播放的集；详情页没有播放态时传 undefined。 */
  nid?: number;
  variant: 'detail' | 'rail' | 'inline' | 'compact';
  /** 宽屏侧坞选集展示形态：grid 为紧凑方格，list 为带完整集名的宽行。 */
  displayMode?: 'grid' | 'list';
  /** 宽屏侧坞中占满剩余高度并开启内部独立滚动（防止大集数拉长左侧播放器）。 */
  fillHeight?: boolean;
};

/**
 * 选集分页：每 50 集一档，200 集不会一次铺满整页。
 *
 * 详情页和播放页共用同一套范围计算；手动切到 51-100 但当前播放集仍在 1-50 时，
 * 不应被自动拉回——只在 nid 真的变化后同步到新集所在的档位。
 */
export function EpisodePager({
  vodId,
  sid,
  urls,
  nid,
  variant,
  displayMode = 'grid',
  fillHeight = false,
}: Props) {
  const activeIndex = nid === undefined ? -1 : urls.findIndex((episode) => episode.nid === nid);
  const [page, setPage] = useState(() => (activeIndex >= 0 ? Math.floor(activeIndex / PAGE_SIZE) : 0));
  const lastNid = useRef(nid);
  const scrollRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (lastNid.current === nid) return;
    lastNid.current = nid;
    if (activeIndex >= 0) setPage(Math.floor(activeIndex / PAGE_SIZE));
  }, [nid, activeIndex]);

  // 播放页右栏/内联选集框仅在自身容器内滚入高亮集，不能调用 scrollIntoView 把整页拖离顶部的播放器。
  useEffect(() => {
    if (variant === 'detail') return;
    const box = scrollRef.current;
    const active = box?.querySelector<HTMLElement>('[data-active="true"]');
    if (!box || !active || box.scrollHeight <= box.clientHeight) return;
    box.scrollTop = Math.max(0, active.offsetTop - box.offsetTop - box.clientHeight / 3);
  }, [nid, page, urls, variant, displayMode]);

  const pageCount = Math.ceil(urls.length / PAGE_SIZE);
  const safePage = Math.min(page, Math.max(0, pageCount - 1));
  const offset = safePage * PAGE_SIZE;
  const visible = urls.slice(offset, offset + PAGE_SIZE);
  const { containerRef: tabsRef, indicatorRef: tabIndicatorRef } = useSlidingIndicator<HTMLDivElement>(
    pageCount > 1 ? safePage : null,
    { mode: 'underline' },
  );

  const isList = variant === 'compact' && displayMode === 'list';
  const gridClass =
    variant === 'detail'
      ? 'grid grid-cols-3 gap-2.5 sm:grid-cols-6 lg:grid-cols-8'
      : variant === 'inline'
        ? 'no-scrollbar mt-4 grid max-h-72 grid-cols-3 gap-2.5 overflow-y-auto sm:grid-cols-6'
        : isList
          ? 'flex flex-col gap-1.5'
          : 'grid grid-cols-5 gap-2';

  const tabsNode =
    pageCount > 1 ? (
      <div
        ref={tabsRef}
        className="sf-ep-tabs mb-3 flex shrink-0 flex-wrap gap-x-5 gap-y-1.5"
        role="tablist"
        aria-label="选集范围"
      >
        {Array.from({ length: pageCount }, (_, index) => {
          const start = index * PAGE_SIZE + 1;
          const end = Math.min(urls.length, (index + 1) * PAGE_SIZE);
          return (
            <button
              key={start}
              type="button"
              role="tab"
              data-slide-key={index}
              aria-selected={safePage === index}
              onClick={() => setPage(index)}
              className={`inline-flex h-7 items-center px-0.5 text-kicker transition-colors ${
                safePage === index ? 'font-medium text-primary' : 'text-tertiary hover:text-secondary'
              }`}
            >
              {start}-{end}
            </button>
          );
        })}
        <span ref={tabIndicatorRef} className="sf-ep-indicator" aria-hidden />
      </div>
    ) : null;

  const listBody = (
    <div ref={fillHeight ? undefined : scrollRef} className={gridClass}>
      {visible.map((episode, index) => {
        const active = nid !== undefined && episode.nid === nid;
        const number = offset + index + 1;
        const fullName = episode.name || `第 ${number} 集`;

        if (isList) {
          return (
            <Link
              key={episode.nid}
              to="/watch/$vodId/$sid/$nid"
              params={{ vodId: String(vodId), sid: String(sid), nid: String(episode.nid) }}
              data-active={active ? 'true' : undefined}
              title={fullName}
              className={`group flex items-center gap-3 rounded-control px-3.5 py-2.5 text-body transition-colors ${
                active
                  ? 'bg-selected font-medium text-on-selected'
                  : 'bg-raised/70 text-secondary hover:bg-overlay hover:text-primary'
              }`}
            >
              <span className={`font-mono text-micro tabular-nums ${active ? 'opacity-80' : 'text-tertiary'}`}>
                {String(number).padStart(2, '0')}
              </span>
              <span className="min-w-0 flex-1 truncate">{fullName}</span>
              {active ? (
                <span className="inline-flex shrink-0 items-center gap-1.5 text-micro">
                  <span className="watch-eq" aria-hidden>
                    <span />
                    <span />
                    <span />
                  </span>
                  <span>播放中</span>
                </span>
              ) : null}
            </Link>
          );
        }

        const label = variant === 'compact' ? number : fullName;
        return (
          <Link
            key={episode.nid}
            to="/watch/$vodId/$sid/$nid"
            params={{ vodId: String(vodId), sid: String(sid), nid: String(episode.nid) }}
            data-active={active ? 'true' : undefined}
            title={fullName}
            className={`watch-ep-card relative flex items-center justify-center px-2 text-body transition-colors ${
              variant === 'compact' ? 'watch-ep-compact' : ''
            } ${
              active
                ? 'bg-selected font-medium text-on-selected'
                : 'bg-raised/85 text-secondary hover:bg-overlay hover:text-primary'
            }`}
          >
            <span className="truncate font-mono text-kicker tabular-nums">{label}</span>
          </Link>
        );
      })}
    </div>
  );

  if (fillHeight) {
    return (
      <div className="flex min-h-0 flex-1 flex-col">
        {tabsNode}
        <div ref={scrollRef} className="watch-ep-scroll min-h-0 flex-1 pr-1">
          {listBody}
        </div>
      </div>
    );
  }

  return (
    <>
      {tabsNode}
      <div className={variant === 'detail' ? 'episode-scroll' : ''}>{listBody}</div>
    </>
  );
}
