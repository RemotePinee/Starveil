import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { DeviceMobile } from '@phosphor-icons/react';
import { useStartup } from '@/shared/api/config';
import { vodKeys } from '@/shared/api/queryKeys';
import { cn } from '@/shared/lib/cn';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { fetchVodPage } from '@/shared/api/vod';

const PAGE_SIZE = 48;

export function ShortPlayPage() {
  const startup = useStartup();
  const [selected, setSelected] = useState(0);
  const types = startup.data?.shortplay_types ?? [];
  const fallbackId = startup.data?.shortplay_type_id ?? 0;
  // 两级分类树的父/子 id 也算"已配置"：后台只填树、不填单 id 时不能当没配。
  const categoryIds = (startup.data?.shortplay_categories ?? []).flatMap((item) => [
    item.id,
    ...(item.children ?? []).map((child) => child.id),
  ]);
  // 后台没配短剧分类就一个请求都不发：`type=0` 在后端是"不限分类"，
  // 会把全站影片当成短剧铺出来。这条与 Android 的 DefaultShortPlayRepository 同口径。
  const configured = types.length > 0 || fallbackId > 0 || categoryIds.length > 0;
  const typeIds = selected > 0
    ? String(selected)
    : types.length > 0
      ? types.map((item) => item.type_id).join(',')
      : categoryIds.join(',');
  const query = useQuery({
    queryKey: vodKeys.list({ shortplay: configured ? typeIds || fallbackId : 'unconfigured', page: 1, limit: PAGE_SIZE }),
    queryFn: ({ signal }) => fetchVodPage({ type_ids: typeIds || undefined, type: typeIds ? undefined : fallbackId, page: 1, limit: PAGE_SIZE }, signal),
    enabled: configured,
    staleTime: 3 * 60 * 1000,
    retry: 1,
  });

  return (
    <main className="mx-auto w-full max-w-7xl px-page pb-20 pt-28">
      <p className="inline-flex items-center gap-2 text-kicker tracking-[0.18em] text-aqua">
        <DeviceMobile className="size-4" aria-hidden />
        SHORT PLAY
      </p>
      <h1 className="mt-2 text-3xl font-semibold tracking-tight text-ink-50 md:text-4xl">短剧</h1>
      <p className="mt-2 text-kicker text-ink-300">竖屏节奏，一集接一集。</p>

      {types.length > 0 ? (
        <div className="no-scrollbar mt-6 flex gap-2 overflow-x-auto pb-1">
          <button
            type="button"
            onClick={() => setSelected(0)}
            className={cn('shrink-0 rounded-pill px-4 py-2 text-kicker transition', selected === 0 ? 'bg-selected font-semibold text-on-selected' : 'border border-ink-600 text-ink-100')}
          >
            全部
          </button>
          {types.map((item) => (
            <button
              key={item.type_id}
              type="button"
              onClick={() => setSelected(item.type_id)}
              className={cn('shrink-0 rounded-pill px-4 py-2 text-kicker transition', selected === item.type_id ? 'bg-selected font-semibold text-on-selected' : 'border border-ink-600 text-ink-100')}
            >
              {item.type_name}
            </button>
          ))}
        </div>
      ) : null}

      {startup.isSuccess && !configured ? (
        <div className="mt-8">
          <EmptyState title="还没配置短剧分类" hint="在后台「基础」里填写短剧分类 ID 后，这里才会出片" />
        </div>
      ) : null}
      {query.isError ? <div className="mt-8"><ErrorState message="短剧加载失败" onRetry={() => void query.refetch()} /></div> : null}
      {configured && query.data && query.data.list.length === 0 ? <div className="mt-8"><EmptyState title="还没有短剧" hint="运营正在补充内容" /></div> : null}

      <div className="mt-8 grid grid-cols-2 gap-gutter sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
        {(query.data?.list ?? []).map((vod) => (
          <Link
            key={vod.vod_id}
            to="/shortplay/$vodId"
            params={{ vodId: String(vod.vod_id) }}
            className="group block overflow-hidden rounded-card border border-ink-700 bg-ink-900/40 transition hover:border-aqua/60"
          >
            <div className="relative aspect-2/3 overflow-hidden bg-gradient-to-br from-ink-700 to-void">
              {vod.vod_pic ? <img src={vod.vod_pic} alt="" loading="lazy" className="size-full object-cover transition duration-500 group-hover:scale-105" /> : null}
              <div className="poster-scrim absolute inset-x-0 bottom-0 px-2.5 pb-2.5 pt-10">
                <p className="line-clamp-1 text-body font-semibold text-onimage">{vod.vod_name}</p>
                <p className="mt-0.5 line-clamp-1 text-micro text-onimage-faint">{vod.vod_remarks}</p>
              </div>
            </div>
          </Link>
        ))}
      </div>
    </main>
  );
}
