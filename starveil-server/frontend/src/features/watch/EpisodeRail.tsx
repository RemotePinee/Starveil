import { Link } from '@tanstack/react-router';
import type { PlaySource } from '@/shared/api/types';

type Props = {
  vodId: number;
  sources: PlaySource[];
  sid: number;
  nid: number;
};

/** 线路与选集：全部是站内链接，切集不整页刷新也不丢登录态。 */
export function EpisodeRail({ vodId, sources, sid, nid }: Props) {
  const current = sources.find((source) => source.sid === sid) ?? sources[0];
  if (!current) return null;

  return (
    <section className="mt-6 rounded-card border border-ink-700 bg-ink-900/40 p-4">
      {sources.length > 1 ? (
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-kicker text-ink-500">线路</span>
          {sources.map((source) => (
            <Link
              key={source.sid}
              to="/watch/$vodId/$sid/$nid"
              params={{ vodId: String(vodId), sid: String(source.sid), nid: String(nid) }}
              className={`rounded-pill border px-3 py-1 text-micro transition ${
                source.sid === current.sid
                  ? 'border-aqua bg-aqua/15 text-aqua'
                  : 'border-ink-600 text-ink-300 hover:border-aqua hover:text-ink-50'
              }`}
            >
              {source.show || source.from || `线路 ${source.sid + 1}`}
            </Link>
          ))}
        </div>
      ) : null}

      <h2 className="mt-4 text-title font-semibold text-ink-50">选集</h2>
      <div className="mt-3 grid grid-cols-4 gap-2 sm:grid-cols-6 md:grid-cols-8">
        {current.urls.map((episode, index) => {
          const active = episode.nid === nid;
          return (
            <Link
              key={episode.nid}
              to="/watch/$vodId/$sid/$nid"
              params={{ vodId: String(vodId), sid: String(current.sid), nid: String(episode.nid) }}
              className={`relative flex items-center justify-center rounded-control border px-2 py-2 text-micro transition ${
                active
                  ? 'border-aqua bg-aqua/15 text-aqua'
                  : 'border-ink-600 text-ink-100 hover:border-aqua'
              }`}
            >
              {episode.locked ? (
                <span className="absolute right-1 top-1 size-1.5 rounded-pill bg-gold" aria-label="需解锁" />
              ) : null}
              {episode.name || `第 ${index + 1} 集`}
            </Link>
          );
        })}
      </div>
      {current.tip ? <p className="mt-3 text-micro text-ink-500">{current.tip}</p> : null}
    </section>
  );
}
