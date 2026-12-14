import { useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { ListBullets, SquaresFour } from '@phosphor-icons/react';
import { useSiteName } from '@/shared/api/config';
import type { PlaySource, VodItem } from '@/shared/api/types';
import { EpisodePager } from '@/shared/ui/EpisodePager';
import { resolveEpisodeForSource } from './watchFailover';
import { WatchSideRelated } from './WatchSideRelated';

const COMPACT_LIST_THRESHOLD = 12;
/** 只有极短剧/电影（<=4 集）才在侧坞下方放「接下来看」，5 集及以上由选集本身完整占满侧坞避免底部挤压截断。 */
const SIDE_RELATED_MAX_EPISODES = 4;

type Props = {
  vodId: number;
  vodName?: string;
  sources: PlaySource[];
  sid: number;
  nid: number;
  /** 嵌在播放页右侧容器里时不再套第二层卡片背景。 */
  bare?: boolean;
  /** 宽屏右栏走等高影院侧坞；窄屏走内联整行。 */
  layout?: 'side' | 'inline';
  relatedVods?: VodItem[];
  blurb?: string;
  score?: string;
  meta?: string[];
};

/** 线路与选集：宽屏侧坞自动适配少集数（精致列表+推荐补位）与多集数（等高固定头+内部滚动方格）。 */
export function EpisodeRail({
  vodId,
  vodName,
  sources,
  sid,
  nid,
  bare,
  layout = 'side',
  relatedVods,
  blurb,
  score,
  meta,
}: Props) {
  const siteName = useSiteName();
  const current = sources.find((source) => source.sid === sid) ?? sources[0];
  const episodeCount = current?.urls.length ?? 0;
  const isSide = layout === 'side';
  const defaultMode: 'grid' | 'list' = isSide && episodeCount <= COMPACT_LIST_THRESHOLD ? 'list' : 'grid';
  const [mode, setMode] = useState<'grid' | 'list'>(defaultMode);

  useEffect(() => {
    setMode(isSide && episodeCount <= COMPACT_LIST_THRESHOLD ? 'list' : 'grid');
  }, [vodId, isSide, episodeCount]);

  if (!current) return null;

  const showSideRelated = isSide && episodeCount <= SIDE_RELATED_MAX_EPISODES;

  if (isSide) {
    return (
      <section className="flex h-full min-h-0 flex-col p-5">
        <div className="flex shrink-0 items-center justify-between gap-3">
          <div className="min-w-0">
            <p className="inline-flex items-center gap-1.5 text-micro text-tertiary">
              <span className="size-1.5 rounded-pill bg-accent" aria-hidden />
              正在播放
            </p>
            <h2 className="mt-0.5 truncate text-title font-semibold text-primary">
              {vodName || `${siteName} 播放器`}
            </h2>
          </div>
          <span className="shrink-0 rounded-pill bg-raised px-2.5 py-1 font-mono text-micro text-secondary tabular-nums">
            {episodeCount > 1 ? `共 ${episodeCount} 集` : '正片'}
          </span>
        </div>

        <div className="mt-4 shrink-0">
          <p className="mb-2 text-micro text-tertiary">播放线路</p>
          <div className="flex flex-wrap gap-1.5">
            {sources.map((source, index) => {
              const targetNid = resolveEpisodeForSource(source, nid);
              const active = source.sid === current.sid;
              return (
                <Link
                  key={source.sid}
                  to="/watch/$vodId/$sid/$nid"
                  params={{ vodId: String(vodId), sid: String(source.sid), nid: String(targetNid) }}
                  className={`inline-flex h-8 items-center justify-center rounded-control px-3.5 text-kicker transition-colors ${
                    active
                      ? 'bg-selected font-medium text-on-selected'
                      : 'bg-raised text-secondary hover:bg-overlay hover:text-primary'
                  }`}
                >
                  {source.show || source.from || `线路 ${index + 1}`}
                </Link>
              );
            })}
          </div>
        </div>

        <div className="mt-5 flex shrink-0 items-center justify-between gap-2 pb-2.5">
          <h3 className="text-kicker font-medium text-secondary">选集</h3>
          {episodeCount > 1 ? (
            <button
              type="button"
              onClick={() => setMode((prev) => (prev === 'grid' ? 'list' : 'grid'))}
              aria-label={mode === 'grid' ? '切换为列表视图' : '切换为网格视图'}
              title={mode === 'grid' ? '列表视图' : '网格视图'}
              className="inline-flex h-7 items-center gap-1 rounded-control px-2 text-micro text-tertiary transition-colors hover:bg-raised hover:text-primary"
            >
              {mode === 'grid' ? (
                <>
                  <ListBullets className="size-3.5" aria-hidden />
                  列表
                </>
              ) : (
                <>
                  <SquaresFour className="size-3.5" aria-hidden />
                  网格
                </>
              )}
            </button>
          ) : null}
        </div>

        {showSideRelated ? (
          <div className="flex min-h-0 flex-1 flex-col">
            <div className="shrink-0">
              <EpisodePager
                vodId={vodId}
                sid={current.sid}
                urls={current.urls}
                nid={nid}
                variant="compact"
                displayMode={mode}
              />
            </div>
            <WatchSideRelated
              vodId={vodId}
              relatedVods={relatedVods}
              blurb={blurb}
              score={score}
              meta={meta}
            />
          </div>
        ) : (
          <EpisodePager
            vodId={vodId}
            sid={current.sid}
            urls={current.urls}
            nid={nid}
            variant="compact"
            displayMode={mode}
            fillHeight
          />
        )}

        {current.tip ? <p className="mt-3 shrink-0 text-micro leading-5 text-tertiary">{current.tip}</p> : null}
      </section>
    );
  }

  return (
    <section className={bare ? '' : 'surface-card p-5'}>
      <h2 className="text-title font-semibold text-primary">播放线路</h2>
      <div className="mt-3 flex flex-wrap gap-2">
        {sources.map((source, index) => {
          const targetNid = resolveEpisodeForSource(source, nid);
          return (
            <Link
              key={source.sid}
              to="/watch/$vodId/$sid/$nid"
              params={{ vodId: String(vodId), sid: String(source.sid), nid: String(targetNid) }}
              className={`inline-flex h-9 min-w-24 items-center justify-center rounded-control px-4 text-kicker transition-colors ${
                source.sid === current.sid
                  ? 'bg-selected font-medium text-on-selected'
                  : 'bg-raised text-secondary hover:text-primary'
              }`}
            >
              {source.show || source.from || `线路 ${index + 1}`}
            </Link>
          );
        })}
      </div>

      <div className="mt-6 flex items-baseline justify-between gap-3">
        <h2 className="display-title text-title text-primary">选集</h2>
        <span className="font-mono text-kicker text-tertiary">{current.urls.length} 集</span>
      </div>
      <EpisodePager
        vodId={vodId}
        sid={current.sid}
        urls={current.urls}
        nid={nid}
        variant="inline"
      />
      {current.tip ? <p className="mt-4 text-micro leading-5 text-tertiary">{current.tip}</p> : null}
    </section>
  );
}
