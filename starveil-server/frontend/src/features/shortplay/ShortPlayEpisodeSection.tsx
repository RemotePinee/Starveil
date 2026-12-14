import { useEffect, useState } from 'react';
import { LockSimple } from '@phosphor-icons/react';
import type { PlaySource, PlayURL } from '@/shared/api/types';
import { useSlidingIndicator } from '@/shared/lib/useSlidingIndicator';

const CHUNK_SIZE = 30;

function tileLabel(episode: PlayURL, number: number): string {
  const raw = episode.name?.trim() ?? '';
  if (!raw || /^第?\s*\d+\s*集?$/.test(raw)) {
    return String(number).padStart(2, '0');
  }
  return raw;
}

type Props = {
  sources: PlaySource[];
  selectedNid: number | null;
  onSelectEpisode: (episode: PlayURL, number: number) => void;
};

/**
 * 短剧分段剧集目录：
 * 每 30 集一档滑动切页（彻底解决 80~120 集铺满整屏与被 slice(0, 80) 截断的问题），
 * 纯等宽数字格，去掉重复 56 次的播放小三角视觉噪音。
 */
export function ShortPlayEpisodeSection({ sources, selectedNid, onSelectEpisode }: Props) {
  const [sourceIdx, setSourceIdx] = useState(0);
  const [chunk, setChunk] = useState(0);

  const safeSourceIdx = Math.min(sourceIdx, Math.max(0, sources.length - 1));
  const currentSource = sources[safeSourceIdx];
  const urls = currentSource?.urls ?? [];
  const total = urls.length;
  const chunkCount = Math.ceil(total / CHUNK_SIZE);
  const safeChunk = Math.min(chunk, Math.max(0, chunkCount - 1));

  useEffect(() => {
    setSourceIdx(0);
    setChunk(0);
  }, [sources]);

  const { containerRef: tabsRef, indicatorRef: tabIndicatorRef } = useSlidingIndicator<HTMLDivElement>(
    chunkCount > 1 ? safeChunk : null,
    { mode: 'underline' },
  );

  if (total === 0) return null;

  const firstLockedIndex = urls.findIndex((item) => Boolean(item.locked));
  const offset = safeChunk * CHUNK_SIZE;
  const visible = urls.slice(offset, offset + CHUNK_SIZE);

  return (
    <section className="page-shell mt-4" aria-label="剧集目录">
      <div className="sp-ep-panel">
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex flex-wrap items-baseline gap-3">
            <h2 className="text-title font-semibold text-primary">剧集目录</h2>
            <span className="font-mono text-kicker text-tertiary">共 {total} 集</span>
            {firstLockedIndex > 0 ? (
              <span className="inline-flex items-center gap-1 rounded-pill bg-raised px-2.5 py-0.5 text-micro text-secondary">
                <LockSimple className="size-3 text-gold" weight="fill" aria-hidden />
                前 {firstLockedIndex} 集免费
              </span>
            ) : null}
          </div>

          {sources.length > 1 ? (
            <div className="flex flex-wrap items-center gap-1.5" role="tablist" aria-label="片源切换">
              {sources.map((src, idx) => (
                <button
                  key={src.sid}
                  type="button"
                  role="tab"
                  aria-selected={safeSourceIdx === idx}
                  onClick={() => {
                    setSourceIdx(idx);
                    setChunk(0);
                  }}
                  className={`inline-flex h-8 items-center rounded-control px-3 text-micro transition-colors ${
                    safeSourceIdx === idx
                      ? 'bg-selected font-medium text-on-selected'
                      : 'bg-raised text-secondary hover:bg-overlay hover:text-primary'
                  }`}
                >
                  {src.show || src.from || `片源 ${idx + 1}`}
                </button>
              ))}
            </div>
          ) : null}
        </div>

        {chunkCount > 1 ? (
          <div
            ref={tabsRef}
            className="sf-ep-tabs mt-4 flex flex-wrap gap-x-5 gap-y-1.5"
            role="tablist"
            aria-label="选集分段"
          >
            {Array.from({ length: chunkCount }, (_, index) => {
              const start = index * CHUNK_SIZE + 1;
              const end = Math.min(total, (index + 1) * CHUNK_SIZE);
              return (
                <button
                  key={start}
                  type="button"
                  role="tab"
                  data-slide-key={index}
                  aria-selected={safeChunk === index}
                  onClick={() => setChunk(index)}
                  className={`inline-flex h-8 items-center px-0.5 font-mono text-kicker tabular-nums transition-colors ${
                    safeChunk === index ? 'font-medium text-primary' : 'text-tertiary hover:text-secondary'
                  }`}
                >
                  {start}-{end}
                </button>
              );
            })}
            <span ref={tabIndicatorRef} className="sf-ep-indicator" aria-hidden />
          </div>
        ) : null}

        <div className="sp-ep-grid mt-5">
          {visible.map((episode, index) => {
            const number = offset + index + 1;
            const fullName = episode.name?.trim() || `第 ${number} 集`;
            const active = selectedNid === episode.nid;
            return (
              <button
                key={episode.nid}
                type="button"
                title={episode.locked ? `${fullName}（App 内解锁）` : fullName}
                aria-label={episode.locked ? `${fullName}，需在 App 内解锁` : fullName}
                aria-pressed={active}
                onClick={() => onSelectEpisode(episode, number)}
                className={`sp-ep-tile${active ? ' is-active' : ''}`}
              >
                <span className="truncate">{tileLabel(episode, number)}</span>
                {episode.locked ? (
                  <span
                    className="absolute right-1.5 top-1.5 size-1.5 rounded-pill bg-gold"
                    aria-hidden
                  />
                ) : null}
              </button>
            );
          })}
        </div>
      </div>
    </section>
  );
}
