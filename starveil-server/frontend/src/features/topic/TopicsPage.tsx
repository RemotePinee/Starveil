import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { Compass } from '@phosphor-icons/react';
import { ErrorState, EmptyState } from '@/shared/ui/States';
import { fetchTopics } from './api';

export function TopicsPage() {
  const query = useQuery({ queryKey: ['topics'], queryFn: fetchTopics, staleTime: 5 * 60 * 1000, retry: 1 });

  return (
    <main className="mx-auto w-full max-w-7xl px-page pb-20 pt-28">
      <p className="inline-flex items-center gap-2 text-kicker tracking-[0.18em] text-aqua">
        <Compass className="size-4" aria-hidden />
        TOPICS
      </p>
      <h1 className="mt-2 text-3xl font-semibold tracking-tight text-ink-50 md:text-4xl">专题</h1>
      <p className="mt-2 text-kicker text-ink-300">按主题整理的片单，比算法更有人味。</p>

      {query.isError ? <div className="mt-8"><ErrorState message="专题加载失败" onRetry={() => void query.refetch()} /></div> : null}
      {query.data && query.data.list.length === 0 ? <div className="mt-8"><EmptyState title="还没有专题" hint="运营正在整理，稍后再来" /></div> : null}

      <div className="mt-8 grid gap-gutter sm:grid-cols-2 lg:grid-cols-3">
        {(query.data?.list ?? []).map((topic) => (
          <Link
            key={topic.topic_id}
            to="/topic/$topicId"
            params={{ topicId: topic.topic_id }}
            className="group overflow-hidden rounded-card border border-ink-700 bg-ink-900/40 transition hover:border-aqua/60"
          >
            <div className="relative aspect-16/9 overflow-hidden bg-gradient-to-br from-ink-700 via-ink-800 to-void">
              <div className="grid size-full place-items-center text-4xl font-semibold text-ink-500/60">
                {topic.topic_name.slice(0, 1)}
              </div>
              {topic.topic_pic ? (
                <img src={topic.topic_pic} alt="" loading="lazy" className="absolute inset-0 size-full object-cover transition duration-500 group-hover:scale-105" />
              ) : null}
              <div className="poster-scrim absolute inset-0" />
            </div>
            <div className="p-4">
              <h2 className="text-title font-semibold text-ink-50">{topic.topic_name}</h2>
              <p className="mt-1 line-clamp-2 text-kicker leading-5 text-ink-300">{topic.topic_blurb || topic.topic_content}</p>
            </div>
          </Link>
        ))}
      </div>
    </main>
  );
}
