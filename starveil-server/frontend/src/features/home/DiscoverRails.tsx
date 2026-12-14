import { useCallback, useState } from 'react';
import { Link, useNavigate } from '@tanstack/react-router';
import type { Progress, Topic } from '@/shared/api/types';
import { IMG_FADE_CLASS, useCoverImage } from '@/shared/lib/useCoverImage';
import { SectionHeader } from '@/shared/ui/SectionHeader';
import { ScrollRail } from './ScrollRail';

/**
 * Web 首页的两个发现模块：专题、继续观看。
 *
 * 与 App 首页的 topic/continue 对应；专题是公开数据，继续观看只对已登录用户请求。
 * 封面缺失或加载失败的条目自动整卡隐藏，避免首页出现占位空框。
 */

function TopicCard({ topic, onBroken }: { topic: Topic; onBroken: (id: string) => void }) {
  const { imgRef, showImage, onError, onLoad } = useCoverImage(topic.topic_pic, undefined, () =>
    onBroken(topic.topic_id),
  );
  if (!showImage) return null;
  return (
    <Link to="/topic/$topicId" params={{ topicId: topic.topic_id }} className="sf-card">
      <div className="sf-card-inner">
        <div className="relative aspect-[1.4] overflow-hidden rounded-poster bg-raised">
          <img
            ref={imgRef}
            src={topic.topic_pic}
            alt=""
            loading="lazy"
            decoding="async"
            onLoad={onLoad}
            onError={onError}
            className={`size-full object-cover ${IMG_FADE_CLASS}`}
          />
          <span className="sf-card-shade" aria-hidden />
        </div>
      </div>
      <span className="sf-card-title">{topic.topic_name}</span>
    </Link>
  );
}

export function TopicRail({ topics }: { topics: Topic[] }) {
  const [brokenIds, setBrokenIds] = useState<string[]>([]);
  const markBroken = useCallback((id: string) => {
    setBrokenIds((prev) => (prev.includes(id) ? prev : [...prev, id]));
  }, []);

  const visible = topics.filter((topic) => Boolean(topic.topic_pic) && !brokenIds.includes(topic.topic_id));
  if (visible.length === 0) return null;
  return (
    <section className="sf-section page-shell">
      <SectionHeader title="专题" />
      <ScrollRail label="专题横向列表">
        {visible.map((topic) => (
          <TopicCard key={topic.topic_id} topic={topic} onBroken={markBroken} />
        ))}
      </ScrollRail>
    </section>
  );
}

function ContinueCard({
  item,
  onBroken,
  onOpen,
}: {
  item: Progress;
  onBroken: (vodId: number) => void;
  onOpen: (href: string) => void;
}) {
  const { imgRef, showImage, onError, onLoad } = useCoverImage(item.vod_pic, undefined, () =>
    onBroken(item.vod_id),
  );
  if (!showImage) return null;
  const href = watchHref(item);
  return (
    <a
      href={href}
      onClick={(event) => {
        event.preventDefault();
        onOpen(href);
      }}
      className="sf-card"
    >
      <div className="sf-card-inner">
        <div className="relative aspect-[1.4] overflow-hidden rounded-poster bg-raised">
          <img
            ref={imgRef}
            src={item.vod_pic}
            alt=""
            loading="lazy"
            decoding="async"
            onLoad={onLoad}
            onError={onError}
            className={`size-full object-cover ${IMG_FADE_CLASS}`}
          />
          <span className="sf-card-shade" aria-hidden />
        </div>
      </div>
      <span className="sf-card-title">{item.vod_name}</span>
      <span className="mt-1 block truncate text-micro text-tertiary">{progressLabel(item.progress_sec)}</span>
    </a>
  );
}

export function ContinueRail({ items }: { items: Progress[] }) {
  const navigate = useNavigate();
  const [brokenIds, setBrokenIds] = useState<number[]>([]);
  const markBroken = useCallback((id: number) => {
    setBrokenIds((prev) => (prev.includes(id) ? prev : [...prev, id]));
  }, []);

  const visible = items.filter((item) => Boolean(item.vod_pic) && !brokenIds.includes(item.vod_id));
  if (visible.length === 0) return null;
  return (
    <section className="sf-section page-shell">
      <SectionHeader title="继续观看" />
      <ScrollRail label="继续观看横向列表">
        {visible.map((item) => (
          <ContinueCard
            key={item.vod_id}
            item={item}
            onBroken={markBroken}
            onOpen={(href) => void navigate({ href })}
          />
        ))}
      </ScrollRail>
    </section>
  );
}

function watchHref(item: Progress): string {
  if (item.source_index > 0 && item.episode_index > 0) {
    return `/watch/${item.vod_id}/${item.source_index}/${item.episode_index}`;
  }
  return `/detail/${item.vod_id}`;
}

function progressLabel(seconds: number): string {
  if (!Number.isFinite(seconds) || seconds <= 0) return '继续观看';
  const minutes = Math.floor(seconds / 60);
  return minutes > 0 ? `已看 ${minutes} 分钟` : '已看不足 1 分钟';
}
