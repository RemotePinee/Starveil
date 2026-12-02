import { Link } from '@tanstack/react-router';
import type { PlaySource } from '@/shared/api/types';
import { EpisodePager } from '@/shared/ui/EpisodePager';

type Props = {
  vodId: number;
  sources: PlaySource[];
  sid: number;
  nid: number;
  /** 嵌在播放页右侧容器里时不再套第二层卡片背景。 */
  bare?: boolean;
  /** 宽屏右栏 3 列；窄屏整行 6 列。 */
  layout?: 'side' | 'inline';
};

/** 线路与选集：全部是站内链接，切集不整页刷新也不丢登录态。 */
export function EpisodeRail({ vodId, sources, sid, nid, bare, layout = 'side' }: Props) {
  const current = sources.find((source) => source.sid === sid) ?? sources[0];
  if (!current) return null;

  return (
    <section className={bare ? '' : 'surface-card p-5'}>
      <h2 className="text-2xl font-semibold text-primary">星幕播放器</h2>
      <div className="mt-4 flex flex-wrap gap-2">
        {sources.map((source, index) => (
          <Link
            key={source.sid}
            to="/watch/$vodId/$sid/$nid"
            params={{ vodId: String(vodId), sid: String(source.sid), nid: String(nid) }}
            className={`inline-flex h-11 min-w-56 items-center justify-center rounded-control px-6 text-body transition-colors ${
              source.sid === current.sid
                ? 'bg-selected font-medium text-on-selected'
                : 'bg-raised text-secondary hover:text-primary'
            }`}
          >
            {source.show || source.from || `线路 ${index + 1}`}
          </Link>
        ))}
      </div>

      <div className="mt-8 flex items-baseline justify-between gap-3">
        <h2 className="display-title text-title text-primary">选集</h2>
        <span className="font-mono text-body text-tertiary">{current.urls.length} 集</span>
      </div>
      <EpisodePager
        vodId={vodId}
        sid={current.sid}
        urls={current.urls}
        nid={nid}
        variant={layout === 'inline' ? 'inline' : 'compact'}
      />
      {current.tip ? <p className="mt-4 text-micro leading-5 text-tertiary">{current.tip}</p> : null}
    </section>
  );
}
