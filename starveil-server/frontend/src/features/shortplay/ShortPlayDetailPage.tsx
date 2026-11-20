import { useEffect } from 'react';
import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { ArrowLeft, Play } from '@phosphor-icons/react';
import { useStartup } from '@/shared/api/config';
import { EmptyState, ErrorState } from '@/shared/ui/States';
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
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <ErrorState message="短剧加载失败" onRetry={() => void query.refetch()} />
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
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <EmptyState title="还没配置短剧分类" hint="在后台「基础」里填写短剧分类 ID 后，这里才会出片" />
      </main>
    );
  }
  if (data && configuredIds.size > 0 && !configuredIds.has(data.type_id)) {
    return (
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <EmptyState title="这部片不在短剧分类里" hint="回短剧列表看看，或去片库搜索" />
      </main>
    );
  }

  return (
    <main className="mx-auto w-full max-w-5xl px-page pb-20 pt-28">
      <Link to="/shortplay" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
        <ArrowLeft className="size-3.5" aria-hidden />
        全部短剧
      </Link>
      {query.isLoading ? <div className="mt-6 h-64 animate-pulse rounded-card bg-ink-800" /> : null}
      {data ? (
        <section className="mt-4 grid gap-6 md:grid-cols-[200px_1fr]">
          <div className="relative aspect-2/3 overflow-hidden rounded-card bg-ink-800">
            {data.vod_pic ? <img src={data.vod_pic} alt="" className="size-full object-cover" /> : null}
          </div>
          <div>
            <p className="text-kicker tracking-[0.18em] text-aqua">SHORT PLAY</p>
            <h1 className="mt-2 text-3xl font-semibold text-ink-50">{data.vod_name}</h1>
            <p className="mt-2 text-kicker text-ink-300">{[data.vod_year, data.vod_area, data.vod_remarks].filter(Boolean).join(' · ')}</p>
            <p className="mt-4 max-w-2xl text-body leading-7 text-ink-300">{data.vod_blurb}</p>

            {source && source.urls.length > 0 ? (
              <div className="mt-6">
                <h2 className="text-title font-semibold text-ink-50">选集</h2>
                <div className="mt-3 grid grid-cols-4 gap-2 sm:grid-cols-6">
                  {source.urls.map((episode, index) => (
                    <Link
                      key={episode.nid}
                      to="/watch/$vodId/$sid/$nid"
                      params={{ vodId: String(data.vod_id), sid: String(source.sid), nid: String(episode.nid) }}
                      className="group relative flex items-center justify-center gap-1 rounded-control border border-ink-600 px-2 py-2.5 text-micro text-ink-100 transition hover:border-aqua"
                    >
                      {episode.locked ? <span className="absolute right-1 top-1 size-1.5 rounded-pill bg-gold" aria-hidden /> : null}
                      <Play weight="fill" className="size-3 text-aqua" aria-hidden />
                      {episode.name || `第 ${index + 1} 集`}
                    </Link>
                  ))}
                </div>
              </div>
            ) : (
              <div className="mt-6"><EmptyState title="暂无可播放剧集" hint="稍后再试或到详情页查看" /></div>
            )}
          </div>
        </section>
      ) : null}
    </main>
  );
}
