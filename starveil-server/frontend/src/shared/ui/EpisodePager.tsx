import { useEffect, useRef, useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { PlayURL } from '@/shared/api/types';
import { useSlidingIndicator } from '@/shared/lib/useSlidingIndicator';

const PAGE_SIZE = 50;

type Props = {
  vodId: number;
  sid: number;
  urls: PlayURL[];
  /** 当前正在播放的集；详情页没有播放态时传 undefined。 */
  nid?: number;
  variant: 'detail' | 'rail' | 'inline' | 'compact';
};

/**
 * 选集分页：每 50 集一档，200 集不会一次铺满整页。
 *
 * 详情页和播放页共用同一套范围计算；唯一的差异是格子样式。
 * 手动切到 51-100 但当前播放集仍在 1-50 时，不应被自动拉回——
 * 只在 nid 真的变化后同步到新集所在的档位。
 */
export function EpisodePager({ vodId, sid, urls, nid, variant }: Props) {
  const activeIndex = nid === undefined ? -1 : urls.findIndex((episode) => episode.nid === nid);
  const [page, setPage] = useState(() => (activeIndex >= 0 ? Math.floor(activeIndex / PAGE_SIZE) : 0));
  const lastNid = useRef(nid);
  const listRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (lastNid.current === nid) return;
    lastNid.current = nid;
    if (activeIndex >= 0) setPage(Math.floor(activeIndex / PAGE_SIZE));
  }, [nid, activeIndex]);

  // 播放页右栏/内联选集框仅在自身容器内滚入高亮集，不能调用 scrollIntoView 把整页拖离顶部的播放器。
  useEffect(() => {
    if (variant === 'detail') return;
    const box = listRef.current;
    const active = box?.querySelector<HTMLElement>('[data-active="true"]');
    if (!box || !active || box.scrollHeight <= box.clientHeight) return;
    box.scrollTop = Math.max(0, active.offsetTop - box.offsetTop - box.clientHeight / 3);
  }, [nid, page, urls, variant]);

  const pageCount = Math.ceil(urls.length / PAGE_SIZE);
  // 切线路后集数可能变少：旧档位越界时先夹到最后一档，避免看起来没有选集。
  const safePage = Math.min(page, Math.max(0, pageCount - 1));
  const offset = safePage * PAGE_SIZE;
  const visible = urls.slice(offset, offset + PAGE_SIZE);
  const { containerRef: tabsRef, indicatorRef: tabIndicatorRef } = useSlidingIndicator<HTMLDivElement>(
    pageCount > 1 ? safePage : null,
    { mode: 'underline' },
  );
  // 详情页直接复用播放页选集卡片视觉与色彩：等宽栅格 + watch-ep-card，统一去除高饱和黄色锁定字。
  const pageClass = variant === 'detail'
    ? 'grid grid-cols-3 gap-2.5 sm:grid-cols-6 lg:grid-cols-8'
    : variant === 'inline'
      ? 'no-scrollbar mt-4 grid max-h-72 grid-cols-3 gap-2.5 overflow-y-auto sm:grid-cols-6'
      : 'no-scrollbar mt-4 grid grid-cols-6 gap-2.5';

  return (
    <>
      {pageCount > 1 ? (
        <div ref={tabsRef} className="sf-ep-tabs mb-3 flex flex-wrap gap-6" role="tablist" aria-label="选集范围">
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
                className={`inline-flex h-7 items-center px-1 text-body transition-colors ${
                  safePage === index
                    ? 'font-medium text-primary'
                    : 'text-tertiary hover:text-secondary'
                }`}
              >
                {start}-{end}
              </button>
            );
          })}
          <span ref={tabIndicatorRef} className="sf-ep-indicator" aria-hidden />
        </div>
      ) : null}

      <div className={variant === 'detail' ? 'episode-scroll' : ''}>
        <div ref={listRef} className={pageClass}>
          {visible.map((episode, index) => {
            const active = nid !== undefined && episode.nid === nid;
            const number = offset + index + 1;
            const label = variant === 'compact' ? number : episode.name || `第 ${number} 集`;
            return (
              <Link
                key={episode.nid}
                to="/watch/$vodId/$sid/$nid"
                params={{ vodId: String(vodId), sid: String(sid), nid: String(episode.nid) }}
                data-active={active ? 'true' : undefined}
                title={typeof label === 'string' ? label : undefined}
                className={`watch-ep-card relative flex items-center justify-center px-2 text-body transition-colors ${
                  variant === 'compact' ? 'watch-ep-compact aspect-square' : ''
                } ${
                  active
                    ? 'bg-selected font-medium text-on-selected'
                    : 'bg-raised text-secondary hover:bg-overlay hover:text-primary'
                }`}
              >
                <span className="truncate">{label}</span>
              </Link>
            );
          })}
        </div>
      </div>
    </>
  );
}
