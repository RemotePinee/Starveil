import { Link } from '@tanstack/react-router';
import type { LiveChannel, Progress, Topic } from '@/shared/api/types';
import { safeExternalHref } from '@/shared/lib/format';
import { SectionHeader } from '@/shared/ui/SectionHeader';
import { CoverFallback } from '@/shared/ui/CoverFallback';
import { ScrollRail } from './ScrollRail';

/**
 * Web 首页的三个发现模块：专题、直播、继续观看。
 *
 * 与 App 首页的 topic/live/continue 对应；专题/直播是公开数据，
 * 继续观看只对已登录用户请求。三块都使用与热度榜相同的 sf-rail，
 * 首页卡片尺寸保持一致。
 */

export function TopicRail({ topics }: { topics: Topic[] }) {
  if (topics.length === 0) return null;
  return (
    <section className="sf-section page-shell">
      <SectionHeader title="专题" to="/topic" linkLabel="全部专题" />
      <ScrollRail label="专题横向列表">
        {topics.map((topic) => (
          <Link
            key={topic.topic_id}
            to="/topic/$topicId"
            params={{ topicId: topic.topic_id }}
            className="sf-card"
          >
            <div className="sf-card-inner">
              <div className="relative aspect-[1.4] overflow-hidden rounded-poster bg-raised">
                {topic.topic_pic ? (
                  <img src={topic.topic_pic} alt="" loading="lazy" className="size-full object-cover" />
                ) : (
                  <CoverFallback />
                )}
                <span className="sf-card-shade" aria-hidden />
              </div>
            </div>
            <span className="sf-card-title">{topic.topic_name}</span>
          </Link>
        ))}
      </ScrollRail>
    </section>
  );
}

export function LiveRail({ channels }: { channels: LiveChannel[] }) {
  if (channels.length === 0) return null;
  return (
    <section className="sf-section page-shell">
      <SectionHeader title="直播" to="/live" linkLabel="全部直播" />
      <ScrollRail label="直播横向列表">
        {channels.map((channel) => {
          const href = safeExternalHref(channel.url);
          return (
          <a
            key={channel.id}
            href={href || '#'}
            target={href ? '_blank' : undefined}
            rel="noopener noreferrer"
            className="sf-card"
          >
            <div className="sf-card-inner">
              <div className="relative aspect-video overflow-hidden rounded-poster bg-raised">
                {channel.img ? (
                  <img src={channel.img} alt="" loading="lazy" className="size-full object-cover" />
                ) : (
                  <CoverFallback />
                )}
                <span className="sf-card-shade" aria-hidden />
                <span className="absolute left-2 top-2 rounded-pill bg-danger px-2 py-0.5 text-micro font-semibold text-onimage">
                  LIVE
                </span>
              </div>
            </div>
            <span className="sf-card-title">{channel.name}</span>
          </a>
          );
        })}
      </ScrollRail>
    </section>
  );
}

export function ContinueRail({ items }: { items: Progress[] }) {
  if (items.length === 0) return null;
  return (
    <section className="sf-section page-shell">
      <SectionHeader title="继续观看" to="/me/history" linkLabel="全部记录" />
      <ScrollRail label="继续观看横向列表">
        {items.map((item) => (
          <a key={item.vod_id} href={watchHref(item)} className="sf-card">
            <div className="sf-card-inner">
              <div className="relative aspect-[1.4] overflow-hidden rounded-poster bg-raised">
                {item.vod_pic ? (
                  <img src={item.vod_pic} alt="" loading="lazy" className="size-full object-cover" />
                ) : (
                  <CoverFallback />
                )}
                <span className="sf-card-shade" aria-hidden />
              </div>
            </div>
            <span className="sf-card-title">{item.vod_name}</span>
            <span className="mt-1 block truncate text-micro text-tertiary">{progressLabel(item.progress_sec)}</span>
          </a>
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
