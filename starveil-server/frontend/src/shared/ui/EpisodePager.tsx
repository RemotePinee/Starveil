import { useEffect, useRef, useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { PlayURL } from '@/shared/api/types';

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

  // 播放页右栏是内部滚动列表：进页面/切集后把当前集滚进可视区，
  // 否则浏览器保留上一次的 scrollTop，会出现「第 1 集却在显示第 31 集」。
  useEffect(() => {
    if (variant === 'detail') return;
    listRef.current?.querySelector<HTMLElement>('[data-active="true"]')?.scrollIntoView({ block: 'nearest' });
  }, [nid, page, urls, variant]);

  const pageCount = Math.ceil(urls.length / PAGE_SIZE);
  // 切线路后集数可能变少：旧档位越界时先夹到最后一档，避免看起来没有选集。
  const safePage = Math.min(page, Math.max(0, pageCount - 1));
  const offset = safePage * PAGE_SIZE;
  const visible = urls.slice(offset, offset + PAGE_SIZE);
  // 参考站：宽屏右栏是 43px 数字方格，窄屏整行是 6 列宽卡；单格高度 41px，列表内部滚动。
  const pageClass = variant === 'detail'
    ? 'detail-episodes'
    : variant === 'inline'
      ? 'no-scrollbar mt-4 grid max-h-72 grid-cols-3 gap-2.5 overflow-y-auto sm:grid-cols-6'
      : 'no-scrollbar mt-4 grid grid-cols-6 gap-2.5';

  return (
    <>
      {pageCount > 1 ? (
        <div className="mb-3 flex flex-wrap gap-6" role="tablist" aria-label="选集范围">
          {Array.from({ length: pageCount }, (_, index) => {
            const start = index * PAGE_SIZE + 1;
            const end = Math.min(urls.length, (index + 1) * PAGE_SIZE);
            return (
              <button
                key={start}
                type="button"
                role="tab"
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
        </div>
      ) : null}

      <div className={variant === 'detail' ? 'episode-scroll' : ''}>
        <div ref={listRef} className={pageClass}>
          {visible.map((episode, index) => {
            const active = episode.nid === nid;
            const number = offset + index + 1;
            return variant === 'detail' ? (
              <Link
                key={episode.nid}
                to="/watch/$vodId/$sid/$nid"
                params={{ vodId: String(vodId), sid: String(sid), nid: String(episode.nid) }}
                data-locked={episode.locked ? 'true' : 'false'}
              >
                {episode.name || `第 ${number} 集`}
              </Link>
            ) : (
              <Link
                key={episode.nid}
                to="/watch/$vodId/$sid/$nid"
                params={{ vodId: String(vodId), sid: String(sid), nid: String(episode.nid) }}
                data-active={active ? 'true' : undefined}
                className={`watch-ep-card relative flex items-center justify-center px-1.5 text-body transition-colors ${
                  variant === 'compact' ? 'watch-ep-compact aspect-square' : ''
                } ${
                  active
                    ? 'bg-selected font-medium text-on-selected'
                    : 'bg-raised text-secondary hover:bg-overlay hover:text-primary'
                }`}
              >
                <span className="truncate">
                  {variant === 'compact' ? number : episode.name || `第 ${number} 集`}
                </span>
              </Link>
            );
          })}
        </div>
      </div>
    </>
  );
}
