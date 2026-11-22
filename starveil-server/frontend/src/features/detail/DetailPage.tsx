import { useEffect } from 'react';
import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { Play } from '@phosphor-icons/react';
import { useStartup } from '@/shared/api/config';
import { fetchVodDetail, watchKeys } from '@/shared/api/play';
import { fetchVodPage } from '@/shared/api/vod';
import { PosterCard } from '@/shared/ui/PosterCard';
import type { PlaySource } from '@/shared/api/types';
import { ErrorState } from '@/shared/ui/States';
import { EpisodePager } from '@/shared/ui/EpisodePager';

function toId(raw: string | undefined): number {
  const value = Number(raw);
  return Number.isInteger(value) && value >= 0 ? value : 0;
}

function firstPlayable(source: PlaySource | undefined) {
  const episode = source?.urls[0];
  if (!source || !episode) return null;
  return { sid: source.sid, nid: episode.nid };
}

/**
 * 站内详情页：复用 SPA 顶栏，海报/剧集数据来自 v1.vod/detail。
 * 公开分享仍由 Go 的 /vod/{id} 承担；这里负责登录态、导航和交互。
 */
export function DetailPage() {
  const { vodId } = useParams({ from: '/detail/$vodId' });
  const startup = useStartup();
  const sections = startup.data?.detail_sections;
  const id = toId(vodId);
  const query = useQuery({
    queryKey: watchKeys.detail(id),
    queryFn: () => fetchVodDetail(id),
    enabled: id > 0,
    staleTime: 60 * 1000,
    retry: 1,
  });
  const data = query.data;
  const source = data?.vod_play_list[0];
  const first = firstPlayable(source);
  const related = useQuery({
    queryKey: ['detail', 'related', data?.type_id],
    queryFn: () => fetchVodPage({ type: data?.type_id, page: 1, limit: 7 }),
    enabled: Boolean(data?.type_id) && sections?.recommend !== 0,
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });

  useEffect(() => {
    document.title = data?.vod_name ? `${data.vod_name} · Starveil` : '影视详情 · Starveil';
  }, [data?.vod_name]);

  if (id <= 0 || query.isError) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <ErrorState message="影片详情加载失败" onRetry={() => void query.refetch()} />
        </div>
      </main>
    );
  }

  if (query.isLoading || !data) {
    return (
      <main className="screen-pad">
        <div className="page-shell">
          <div className="h-80 animate-pulse rounded-panel bg-raised" />
        </div>
      </main>
    );
  }

  const meta = [data.vod_year, data.vod_area, data.type_name, data.vod_remarks].filter(Boolean);

  return (
    <main>
      <section className="detail-hero">
        {data.vod_pic ? <img src={data.vod_pic} alt="" className="detail-bg" /> : <div className="detail-fallback" />}
        <div className="detail-shade" />
        <div className="page-shell">
          <div className="detail-copy">
            <p className="detail-kicker">影视详情 · Starveil</p>
            <h1 className="detail-title">{data.vod_name}</h1>
            <ul className="detail-tags">
              {meta.map((item) => (
                <li key={item}>{item}</li>
              ))}
              {data.vod_score && Number(data.vod_score) > 0 && sections?.score !== 0 ? (
                <li className="is-score">{data.vod_score}</li>
              ) : null}
            </ul>
            <p className="detail-desc">{data.vod_blurb || '暂无简介。'}</p>
            <div className="detail-actions">
              {first ? (
                <Link
                  to="/watch/$vodId/$sid/$nid"
                  params={{ vodId: String(data.vod_id), sid: String(first.sid), nid: String(first.nid) }}
                  className="detail-play"
                >
                  <Play weight="fill" className="size-4" aria-hidden />
                  播放
                </Link>
              ) : null}
              <Link to="/filter" className="detail-ghost">
                更多影片
              </Link>
            </div>
          </div>
        </div>
      </section>

      <div className="page-shell">
        {data.vod_play_list.map((line) => (
          <section key={line.sid} className="detail-section">
            <div className="detail-section-head">
              <h2 className="detail-section-title">{line.show || line.from || `线路 ${line.sid + 1}`}</h2>
              <span className="detail-count">{line.urls.length} 集</span>
            </div>
            <EpisodePager vodId={data.vod_id} sid={line.sid} urls={line.urls} variant="detail" />
          </section>
        ))}
        {data.vod_play_list.length === 0 ? (
          <div className="detail-section">
            <div className="detail-count">暂无可播放线路</div>
          </div>
        ) : null}

        {related.data && related.data.list.length > 0 && sections?.recommend !== 0 ? (
          <section className="detail-section">
            <div className="detail-section-head">
              <h2 className="detail-section-title">相关影片</h2>
            </div>
            <div className="sf-poster-grid">
              {related.data.list
                .filter((item) => item.vod_id !== data.vod_id)
                .slice(0, 7)
                .map((item) => (
                  <PosterCard key={item.vod_id} vod={item} ratio="card" className="w-full" />
                ))}
            </div>
          </section>
        ) : null}
      </div>
    </main>
  );
}
