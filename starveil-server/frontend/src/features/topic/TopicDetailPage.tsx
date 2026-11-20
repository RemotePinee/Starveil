import { useEffect } from 'react';
import { Link, useParams } from '@tanstack/react-router';
import { useQuery } from '@tanstack/react-query';
import { ArrowLeft } from '@phosphor-icons/react';
import { PosterCard } from '@/shared/ui/PosterCard';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { fetchTopicDetail } from './api';

export function TopicDetailPage() {
  const { topicId } = useParams({ from: '/topic/$topicId' });
  const query = useQuery({
    queryKey: ['topic', topicId],
    queryFn: () => fetchTopicDetail(topicId),
    staleTime: 5 * 60 * 1000,
    retry: 1,
  });

  useEffect(() => {
    document.title = query.data?.topic_name ? `${query.data.topic_name} · Starveil` : '专题 · Starveil';
  }, [query.data?.topic_name]);

  if (query.isError) {
    return (
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <ErrorState message="专题加载失败" onRetry={() => void query.refetch()} />
      </main>
    );
  }

  const data = query.data;
  return (
    <main className="pb-20">
      <section className="relative isolate min-h-80 overflow-hidden">
        <div className="absolute inset-0 -z-20 bg-gradient-to-br from-ink-700 via-ink-900 to-void" />
        {data?.topic_pic ? <img src={data.topic_pic} alt="" className="absolute inset-0 -z-20 size-full object-cover opacity-70" /> : null}
        <div className="hero-scrim absolute inset-0 -z-10" />
        <div className="mx-auto flex min-h-80 w-full max-w-7xl flex-col justify-end px-page pb-10 pt-32">
          <Link to="/topic" className="mb-6 inline-flex w-fit items-center gap-1 text-micro text-onimage-soft transition hover:text-aqua">
            <ArrowLeft className="size-3.5" aria-hidden />
            全部专题
          </Link>
          <p className="text-kicker tracking-[0.18em] text-aqua">TOPIC</p>
          <h1 className="mt-2 max-w-3xl text-3xl font-semibold tracking-tight text-onimage md:text-5xl">
            {data?.topic_name || '专题'}
          </h1>
          <p className="mt-3 max-w-2xl text-body leading-6 text-onimage-soft">{data?.topic_blurb || data?.topic_content}</p>
        </div>
      </section>

      <section className="mx-auto mt-10 w-full max-w-7xl px-page">
        {query.isLoading ? <div className="h-40 animate-pulse rounded-card bg-ink-800" /> : null}
        {data && data.vod_list.length === 0 ? <EmptyState title="专题里还没有影片" hint="运营正在补充片单" /> : null}
        {data && data.vod_list.length > 0 ? (
          <>
            <h2 className="mb-4 text-title font-semibold text-ink-50">片单</h2>
            <div className="grid grid-cols-2 gap-gutter sm:grid-cols-3 md:grid-cols-4 xl:grid-cols-6">
              {data.vod_list.map((vod) => (
                <PosterCard key={vod.vod_id} vod={vod} className="w-full md:w-full" />
              ))}
            </div>
          </>
        ) : null}
      </section>
    </main>
  );
}
