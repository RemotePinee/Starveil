import { useEffect } from 'react';
import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { ArrowLeft, Play } from '@phosphor-icons/react';
import { useStartup } from '@/shared/api/config';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';
import { fetchShortPlayDetail } from './api';

export function ShortPlayDetailPage() {
  const { vodId } = useParams({ from: '/shortplay/$vodId' });
  const id = Number(vodId);
  const startup = useStartup();
  const query = useQuery({
    queryKey: ['shortplay', 'detail', id],
    queryFn: () => fetchShortPlayDetail(id),
    enabled: Number.isInteger(id) && id > 0,
    staleTime: 3 * 60 * 1000,
    retry: 1,
  });

  useEffect(() => {
    document.title = query.data?.vod_name ? `${query.data.vod_name} · 短剧` : '短剧 · Starveil';
  }, [query.data?.vod_name]);

  if (!Number.isInteger(id) || id <= 0 || query.isError) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <ErrorState message="短剧加载失败" onRetry={() => void query.refetch()} />
        </div>
      </main>
    );
  }

  const data = query.data;
  const source = data?.vod_play_list[0];

  // 与列表页同口径：没配短剧分类就不该有短剧详情；
  // 直接拿普通影片的 id 拼 /shortplay/xxx 打开时，也要挡掉而不是当短剧渲染。
  const configuredIds = new Set<number>();
  if (startup.data) {
    if (startup.data.shortplay_type_id > 0) configuredIds.add(startup.data.shortplay_type_id);
    for (const item of startup.data.shortplay_types) configuredIds.add(item.type_id);
    for (const parent of startup.data.shortplay_categories ?? []) {
      configuredIds.add(parent.id);
      for (const child of parent.children ?? []) configuredIds.add(child.id);
    }
  }
  if (startup.isSuccess && configuredIds.size === 0) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <EmptyState title="还没配置短剧分类" hint="在后台「基础」里填写短剧分类 ID 后，这里才会出片" />
        </div>
      </main>
    );
  }
  if (data && configuredIds.size > 0 && !configuredIds.has(data.type_id)) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <EmptyState title="这部片不在短剧分类里" hint="回短剧列表看看，或去片库搜索" />
        </div>
      </main>
    );
  }

  return (
    <main className="relative isolate overflow-hidden">
      <div className="absolute inset-x-0 top-0 -z-20 h-130 bg-[radial-gradient(ellipse_at_70%_0%,var(--color-accent-soft),transparent_58%)]" />
      <div className="screen-pad">
        <div className="page-shell">
          <Link
            to="/shortplay"
            className="inline-flex items-center gap-1.5 text-micro text-secondary transition-colors hover:text-primary"
          >
            <ArrowLeft className="size-3.5" aria-hidden />
            全部短剧
          </Link>

          {query.isLoading ? (
            <div className="mt-8 grid gap-10 md:grid-cols-[260px_1fr]">
              <div className="aspect-2/3 animate-pulse rounded-panel bg-raised" />
              <div className="space-y-4">
                <div className="h-3 w-24 animate-pulse rounded-pill bg-raised" />
                <div className="h-14 w-2/3 animate-pulse rounded-card bg-raised" />
                <div className="h-3 w-1/2 animate-pulse rounded-pill bg-raised" />
              </div>
            </div>
          ) : null}

          {data ? (
            <div className="mt-8 grid gap-10 md:grid-cols-[260px_1fr] lg:gap-16">
              <div className="relative mx-auto aspect-2/3 w-full max-w-65 overflow-hidden rounded-panel bg-raised md:mx-0">
                {data.vod_pic ? (
                  <img src={data.vod_pic} alt="" className="size-full object-cover" />
                ) : (
                  <div className="absolute inset-0 grid place-items-center bg-[linear-gradient(155deg,var(--color-overlay),var(--color-sunken))]">
                    <span className="font-display text-hero text-primary/10">{data.vod_name.slice(0, 1)}</span>
                  </div>
                )}
                <div className="poster-scrim absolute inset-x-0 bottom-0 h-28" />
              </div>

              <div className="min-w-0">
                <p className="eyebrow text-accent">Short play</p>
                <h1 className="display-title mt-4 text-display text-primary">{data.vod_name}</h1>
                <p className="mt-4 text-body text-secondary">
                  {[data.vod_year, data.vod_area, data.vod_remarks].filter(Boolean).join(' · ')}
                </p>
                <p className="mt-6 max-w-2xl text-body leading-7 text-secondary">{data.vod_blurb}</p>

                {source && source.urls.length > 0 ? (
                  <div className="mt-10">
                    <div className="flex items-baseline justify-between gap-4">
                      <h2 className="display-title text-title text-primary">选集</h2>
                      <span className="font-mono text-micro text-tertiary">{source.urls.length} 集</span>
                    </div>
                    <div className="mt-4 flex max-h-60 flex-wrap gap-2 overflow-y-auto pr-2">
                      {source.urls.slice(0, 80).map((episode, index) => (
                        <Link
                          key={episode.nid}
                          to="/watch/$vodId/$sid/$nid"
                          params={{ vodId: String(data.vod_id), sid: String(source.sid), nid: String(episode.nid) }}
                          className="group relative inline-flex h-10 min-w-14 items-center justify-center gap-1.5 rounded-control bg-surface px-3 text-kicker text-primary transition-colors hover:bg-raised"
                        >
                          {episode.locked ? <span className="absolute right-2 top-2 size-1 rounded-pill bg-gold" aria-hidden /> : null}
                          <Play weight="fill" className="size-3 text-accent" aria-hidden />
                          {episode.name || `第 ${index + 1} 集`}
                        </Link>
                      ))}
                    </div>
                    <Link
                      to="/watch/$vodId/$sid/$nid"
                      params={{
                        vodId: String(data.vod_id),
                        sid: String(source.sid),
                        nid: String(source.urls[0]?.nid ?? 1),
                      }}
                      className={buttonClass('primary', 'lg', 'mt-8')}
                    >
                      <Play weight="fill" className="size-4" aria-hidden />
                      从第 1 集开始
                    </Link>
                  </div>
                ) : (
                  <div className="mt-10">
                    <EmptyState title="暂无可播放剧集" hint="稍后再试或到详情页查看" compact />
                  </div>
                )}
              </div>
            </div>
          ) : null}
        </div>
      </div>
    </main>
  );
}
