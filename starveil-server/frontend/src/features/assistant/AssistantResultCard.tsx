/**
 * 助手结果卡片（Web 版，编辑感 variant）。
 *
 * 与全局 MediaCard/PosterCard 的区别：这里展示排名序号、信息 chips、推荐理由，
 * 主体点击进详情，右下角独立播放按钮直达播放页。
 *
 * 结构硬约束（架构 v7 + 安全检查）：
 * - 主体 `<a>` 与播放按钮是兄弟节点，不嵌套（非法 HTML 且事件会串）；
 * - 播放按钮 `stopPropagation` + `preventDefault`，44px 热区，不与主体重叠；
 * - 没有 play_target 时按钮隐藏，主体仍可进详情；
 * - reason 按纯文本渲染（React 默认转义），不渲染链接。
 */
import { Link } from '@tanstack/react-router';
import { Play } from '@phosphor-icons/react';
import type { AssistantCard } from '@/shared/api/assistant';
import { trackClientEvent } from '@/shared/api/clientEvent';

export function AssistantResultCard({
  card,
  index,
}: {
  card: AssistantCard;
  /** 1-based 序号，同时作为埋点 position 与展示排名 */
  index: number;
}) {
  const position = `assistant:${index}`;
  const meta = [card.vod_year, card.vod_area, card.type_name].filter(Boolean).join(' · ');

  return (
    <article className="relative overflow-hidden rounded-xl bg-raised">
      <Link
        to="/vod/$id"
        params={{ id: String(card.vod_id) }}
        className="block p-4 pr-16"
        onClick={() =>
          trackClientEvent({ event: 'vod_card_click', vod_id: card.vod_id, target: 'detail', position })
        }
      >
        <div className="flex gap-4">
          <span className="shrink-0 font-mono text-2xl font-bold leading-none text-tertiary">
            {index}
          </span>
          <div className="min-w-0 flex-1">
            <h3 className="truncate text-body font-semibold text-primary">{card.vod_name}</h3>
            {meta ? <p className="mt-1 truncate text-micro text-tertiary">{meta}</p> : null}
            {card.vod_blurb ? (
              <p className="mt-2 line-clamp-2 text-micro leading-5 text-secondary">{card.vod_blurb}</p>
            ) : null}
            {card.reason ? (
              // 安全检查 P1 第 8 条：reason 来自采集脏数据，只按纯文本渲染。
              // React 默认转义，这里不做 dangerouslySetInnerHTML，也不渲染链接。
              <p className="mt-2 line-clamp-2 text-micro leading-5 text-tertiary">{card.reason}</p>
            ) : null}
          </div>
        </div>
      </Link>

      {card.play_target ? (
        <Link
          to="/play/$id"
          params={{ id: String(card.vod_id) }}
          search={{ sid: String(card.play_target.sid), ep: String(card.play_target.episode) }}
          aria-label={`播放 ${card.vod_name}`}
          className="absolute bottom-4 right-4 grid size-11 place-items-center rounded-full bg-accent text-on-accent transition-transform hover:scale-105"
          onClick={(event) => {
            // 兄弟节点仍要阻断冒泡：避免外层容器将来加点击行为时误触发
            event.stopPropagation();
            trackClientEvent({
              event: 'vod_card_click',
              vod_id: card.vod_id,
              target: 'play',
              position,
            });
          }}
        >
          <Play className="size-5" weight="fill" aria-hidden />
        </Link>
      ) : null}
    </article>
  );
}
