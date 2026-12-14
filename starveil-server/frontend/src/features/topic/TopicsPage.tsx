import { useEffect } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Link } from '@tanstack/react-router';
import { useSiteName } from '@/shared/api/config';
import type { Topic } from '@/shared/api/types';
import { ErrorState, EmptyState, PosterGridSkeleton } from '@/shared/ui/States';
import { PageHeader } from '@/shared/ui/PageHeader';
import { fetchTopics } from '@/shared/api/community';
import { IMG_FADE_CLASS, useCoverImage } from '@/shared/lib/useCoverImage';

function TopicCard({ topic, priority }: { topic: Topic; priority: boolean }) {
  const { imgRef, showImage, onError, onLoad } = useCoverImage(topic.topic_pic);
  return (
    <Link to="/topic/$topicId" params={{ topicId: topic.topic_id }} className="group min-w-0">
      <div className="relative aspect-video overflow-hidden rounded-poster bg-raised">
        {showImage ? (
          <img
            ref={imgRef}
            src={topic.topic_pic}
            alt=""
            loading={priority ? 'eager' : 'lazy'}
            decoding="async"
            onLoad={onLoad}
            onError={onError}
            className={`size-full object-cover transition-transform duration-500 group-hover:scale-105 ${IMG_FADE_CLASS}`}
          />
        ) : (
          <div className="grid size-full place-items-center bg-[radial-gradient(circle_at_70%_20%,var(--color-accent-soft),transparent_58%),linear-gradient(140deg,var(--color-raised),var(--color-cinema))]">
            <span className="text-title font-semibold text-onimage/30">{topic.topic_name.slice(0, 1)}</span>
          </div>
        )}
        <span className="absolute inset-0 bg-canvas/0 transition-colors group-hover:bg-canvas/20" />
      </div>
      <h2 className="mt-2.5 line-clamp-1 text-body font-medium text-primary transition-colors group-hover:text-accent">
        {topic.topic_name}
      </h2>
      <p className="mt-0.5 line-clamp-1 text-kicker text-tertiary">
        {topic.topic_blurb || topic.topic_content}
      </p>
    </Link>
  );
}

export function TopicsPage() {
  const siteName = useSiteName();
  const query = useQuery({ queryKey: ['topics'], queryFn: fetchTopics, staleTime: 5 * 60 * 1000, retry: 1 });
  const topics = query.data?.list ?? [];

  useEffect(() => {
    document.title = `专题 · ${siteName}`;
  }, [siteName]);

  return (
    <main className="screen-pad">
      <div className="page-shell">
        <PageHeader
          title="专题"
          lead="按主题整理的片单，比算法更有人味。"
          actions={query.data ? <span className="text-kicker text-tertiary">{topics.length} 个片单</span> : undefined}
        />

        <div className="sf-listing">
        {query.isError ? (
          <div>
            <ErrorState message="专题加载失败" onRetry={() => void query.refetch()} />
          </div>
        ) : null}
        {query.isLoading && !query.data ? <PosterGridSkeleton count={6} /> : null}
        {query.data && topics.length === 0 ? (
          <div>
            <EmptyState title="还没有专题" hint="运营正在整理，稍后再来" compact />
          </div>
        ) : null}

        {topics.length > 0 ? (
          <div className="grid grid-cols-1 gap-x-gutter gap-y-8 sm:grid-cols-2 lg:grid-cols-3">
            {topics.map((topic, index) => (
              <TopicCard key={topic.topic_id} topic={topic} priority={index < 6} />
            ))}
          </div>
        ) : null}
        </div>
      </div>
    </main>
  );
}
