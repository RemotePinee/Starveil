import { useEffect } from 'react';
import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { ArrowLeft } from '@phosphor-icons/react';
import { useSiteName } from '@/shared/api/config';
import { PosterCard } from '@/shared/ui/PosterCard';
import { EmptyState, ErrorState, PosterGridSkeleton } from '@/shared/ui/States';
import { SectionHeader } from '@/shared/ui/SectionHeader';
import { fetchTopicDetail } from './api';

export function TopicDetailPage() {
  const siteName = useSiteName();
  const { topicId } = useParams({ from: '/topic/$topicId' });
  const query = useQuery({
    queryKey: ['topic', topicId],
    queryFn: () => fetchTopicDetail(topicId),
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });

  useEffect(() => {
    document.title = query.data?.topic_name ? `${query.data.topic_name} · ${siteName}` : `专题 · ${siteName}`;
  }, [query.data?.topic_name, siteName]);

  if (query.isError) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <ErrorState message="专题加载失败" onRetry={() => void query.refetch()} />
        </div>
      </main>
    );
  }

  const data = query.data;
  return (
    <main>
      <section className="relative isolate overflow-hidden">
        <div className="absolute inset-0 -z-20 bg-[radial-gradient(ellipse_at_70%_18%,var(--color-accent-soft),transparent_50%),linear-gradient(145deg,var(--color-cinema-overlay),var(--color-cinema)_76%)]" />
        {data?.topic_pic ? (
          <img src={data.topic_pic} alt="" className="absolute inset-0 -z-20 size-full object-cover opacity-70" />
        ) : null}
        <div className="hero-scrim absolute inset-0 -z-10" />
        <div className="page-shell flex min-h-130 flex-col justify-end pb-16 pt-36 md:min-h-[62svh]">
          <Link
            to="/topic"
            className="mb-8 inline-flex w-fit items-center gap-1.5 text-micro text-onimage-soft transition-colors hover:text-onimage"
          >
            <ArrowLeft className="size-3.5" aria-hidden />
            全部专题
          </Link>
          <h1 className="display-title max-w-4xl text-display text-onimage">{data?.topic_name || '专题'}</h1>
          <p className="mt-4 max-w-2xl text-body leading-7 text-onimage-soft">
            {data?.topic_blurb || data?.topic_content}
          </p>
          <p className="mt-6 font-mono text-micro text-onimage-faint">
            {String(data?.vod_list.length ?? 0).padStart(2, '0')} 部影片
          </p>
        </div>
      </section>

      <section className="page-shell pt-[var(--spacing-section)]">
        <SectionHeader title="片单" subtitle="这个专题里收录的影片。" />
        {query.isLoading ? <PosterGridSkeleton /> : null}
        {data && data.vod_list.length === 0 ? (
          <EmptyState title="专题里还没有影片" hint="运营正在补充片单" />
        ) : null}
        {data && data.vod_list.length > 0 ? (
          <div className="grid grid-cols-2 gap-x-gutter gap-y-9 sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
            {data.vod_list.map((vod) => (
              <PosterCard key={vod.vod_id} vod={vod} className="w-full md:w-full" />
            ))}
          </div>
        ) : null}
      </section>
    </main>
  );
}
