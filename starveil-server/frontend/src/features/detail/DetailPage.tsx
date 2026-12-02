import { useCallback, useEffect, useState } from 'react';
import { useLocation, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { useSiteName, useStartup } from '@/shared/api/config';
import { fetchVodDetail, watchKeys } from '@/shared/api/play';
import { fetchVodPage } from '@/shared/api/vod';
import type { PlaySource } from '@/shared/api/types';
import { EpisodePager } from '@/shared/ui/EpisodePager';
import { PosterCard } from '@/shared/ui/PosterCard';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { useTwoRowGrid } from '@/shared/lib/useTwoRowGrid';
import { DetailHero } from './DetailHero';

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
  // strict: false：/detail/$vodId 与别名 /vod/$id 共用同一个页面组件，
  // 两边参数名不同（vodId vs id），统一按宽松模式取。
  const params = useParams({ strict: false }) as { vodId?: string; id?: string };
  const vodId = params.vodId ?? params.id;
  // 列表卡片会把封面带进来（见 PosterCard 的 state）：详情接口回来之前先用它铺 hero
  const navState = useLocation({
    select: (s) => s.state as { poster?: string; name?: string; meta?: string[]; blurb?: string } | undefined,
  });
  const startup = useStartup();
  const sections = startup.data?.detail_sections;
  const id = toId(vodId);
  const [brokenRelatedIds, setBrokenRelatedIds] = useState<number[]>([]);

  useEffect(() => {
    setBrokenRelatedIds([]);
  }, [id]);

  const markRelatedBroken = useCallback((brokenId: number) => {
    setBrokenRelatedIds((prev) => (prev.includes(brokenId) ? prev : [...prev, brokenId]));
  }, []);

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
  const hasServerRelated = Boolean(data?.vod_related && data.vod_related.length > 0);
  const relatedFallback = useQuery({
    queryKey: ['detail', 'related', data?.type_id],
    queryFn: () => fetchVodPage({ type: data?.type_id, page: 1, limit: 20 }),
    enabled: Boolean(data?.type_id) && sections?.recommend !== 0 && !hasServerRelated,
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });

  const rawRelatedSource = hasServerRelated ? (data?.vod_related ?? []) : (relatedFallback.data?.list ?? []);
  const relatedPool = data
    ? rawRelatedSource.filter(
        (item) => item.vod_id !== data.vod_id && Boolean(item.vod_pic) && !brokenRelatedIds.includes(item.vod_id),
      )
    : [];
  const twoRow = useTwoRowGrid(relatedPool.length);

  const siteName = useSiteName();

  useEffect(() => {
    document.title = data?.vod_name ? `${data.vod_name} · ${siteName}` : `影视详情 · ${siteName}`;
  }, [data?.vod_name, siteName]);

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
    return <DetailSkeleton state={navState} />;
  }

  const meta = [data.vod_year, data.vod_area, data.type_name, data.vod_remarks].filter(Boolean);
  const showScore = Boolean(data.vod_score) && Number(data.vod_score) > 0 && sections?.score !== 0;
  const visibleRelated = relatedPool.slice(0, twoRow.limit);

  return (
    <main>
      <DetailHero vod={data} meta={meta} showScore={showScore} playTarget={first} />

      <div className="page-shell">
        {data.vod_play_list.map((line, index) => (
          <section key={line.sid} className="detail-section">
            <div className="detail-section-head">
              <h2 className="detail-section-title">{line.show || line.from || `线路 ${index + 1}`}</h2>
              <span className="detail-count">{line.urls.length} 集</span>
            </div>
            <EpisodePager vodId={data.vod_id} sid={line.sid} urls={line.urls} variant="detail" />
          </section>
        ))}
        {data.vod_play_list.length === 0 ? (
          <div className="detail-section">
            <EmptyState title="暂无可播放线路" compact />
          </div>
        ) : null}

        {visibleRelated.length > 0 && sections?.recommend !== 0 ? (
          <section className="detail-section">
            <div className="detail-section-head">
              <h2 className="detail-section-title">相关影片</h2>
            </div>
            <div className={twoRow.className} style={twoRow.style}>
              {visibleRelated.map((item) => (
                <PosterCard
                  key={item.vod_id}
                  vod={item}
                  ratio="card"
                  hideOnError
                  onImageError={markRelatedBroken}
                  className="w-full"
                />
              ))}
            </div>
          </section>
        ) : null}
      </div>
    </main>
  );
}

/**
 * 详情首帧：形状与真实 hero 完全一致，只是内容先用列表带过来的摘要。
 *
 * 复用 hero 自己的类名（detail-hero / detail-copy / detail-title …），
 * 数据到达后只替换字段，位置与尺寸零跳动。
 */
function DetailSkeleton({ state }: { state?: { poster?: string; name?: string; meta?: string[]; blurb?: string } }) {
  const siteName = useSiteName();
  return (
    <section className="detail-hero" data-hero-status={state?.poster ? 'ready' : 'loading'}>
      <div className="detail-fallback" aria-hidden />
      {state?.poster ? (
        <img
          src={state.poster}
          alt=""
          decoding="async"
          fetchPriority="high"
          className="detail-bg is-ready is-portrait"
        />
      ) : null}
      <div className="detail-shade" />

      <div className="page-shell detail-hero-grid">
        <div className="detail-copy">
          <p className="detail-kicker">影视详情 · {siteName}</p>
          <h1 className="detail-title">{state?.name ?? '\u00a0'}</h1>
          <ul className="detail-tags">
            {(state?.meta ?? []).map((item) => (
              <li key={item}>{item}</li>
            ))}
            {state?.meta?.length ? null : <li className="opacity-40">加载中</li>}
          </ul>
          <p className="detail-desc">{state?.blurb || '\u00a0'}</p>
          <div className="detail-actions">
            <span className="detail-play opacity-40" aria-hidden>
              播放
            </span>
          </div>
        </div>

        {state?.poster ? (
          <figure className="detail-poster-dock" aria-hidden>
            <img src={state.poster} alt="" className="detail-poster-img" />
          </figure>
        ) : null}
      </div>
    </section>
  );
}
