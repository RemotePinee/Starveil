/**
 * 助手结果卡片与桌面双列片单栅格（Web 版）。
 *
 * 布局策略：
 * - 单部结果：横版精选聚焦卡；
 * - ≥2 部结果：桌面双列高密度横卡栅格（默认首屏铺 4 部，超过 4 部可就地展开）；
 * - 点击看详情或立即播放时通知面板优雅退场，同时保留当前会话上下文以便返回后继续查看。
 */
import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import {
  BookmarkSimple,
  CaretDown,
  CaretRight,
  CaretUp,
  Check,
  DeviceMobile,
  FilmSlate,
  Play,
  Star,
} from '@phosphor-icons/react';
import { requestAssistantWishlist, type AssistantCard } from '@/shared/api/assistant';
import { trackClientEvent } from '@/shared/api/clientEvent';
import { useCoverImage } from '@/shared/lib/useCoverImage';
import { CoverFallback } from '@/shared/ui/CoverFallback';
import { useOptionalAssistant } from './AssistantProvider';

const INITIAL_VISIBLE_CARDS = 4;

export function AssistantCardsRail({ cards }: { cards: AssistantCard[] }) {
  const [expanded, setExpanded] = useState(false);

  if (cards.length === 0) return null;
  if (cards.length === 1) {
    return <SpotlightCard card={cards[0]!} index={1} />;
  }

  const visibleCards = expanded ? cards : cards.slice(0, INITIAL_VISIBLE_CARDS);
  const hiddenCount = cards.length - visibleCards.length;
  const catalogCards = visibleCards.filter((c) => c.availability !== 'unlisted' && c.vod_id > 0);
  const unlistedCards = visibleCards.filter((c) => c.availability === 'unlisted' || c.vod_id <= 0);

  return (
    <div className="assistant-msg-in flex flex-col gap-2">
      {catalogCards.length === 1 ? (
        <SpotlightCard card={catalogCards[0]!} index={1} />
      ) : catalogCards.length > 1 ? (
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
          {catalogCards.map((card, index) => (
            <CompactGridCard key={`vod-${card.vod_id}`} card={card} index={index + 1} />
          ))}
        </div>
      ) : null}

      {unlistedCards.length > 0 ? (
        <div className="flex flex-col gap-2">
          {unlistedCards.map((card, index) => (
            <UnlistedCard key={`unlisted-${card.vod_name}-${index}`} card={card} />
          ))}
        </div>
      ) : null}

      {cards.length > INITIAL_VISIBLE_CARDS ? (
        <button
          type="button"
          onClick={() => setExpanded((v) => !v)}
          className="inline-flex h-8 w-full items-center justify-center gap-1 rounded-panel bg-[var(--sf-assistant-card)] text-micro font-medium text-secondary ring-1 ring-inset ring-[var(--sf-hairline-soft)] transition-colors hover:bg-[var(--sf-assistant-card-hover)] hover:text-primary hover:ring-[var(--sf-hairline)]"
        >
          {expanded ? (
            <>
              <CaretUp className="size-3.5" aria-hidden />
              收起部分推荐
            </>
          ) : (
            <>
              <CaretDown className="size-3.5" aria-hidden />
              查看全部 {cards.length} 部（还有 {hiddenCount} 部）
            </>
          )}
        </button>
      ) : null}
    </div>
  );
}

/** 桌面双列高密度横卡：清晰层级边框 + 完整 2 行片名 + 快捷播控。 */
function CompactGridCard({ card, index }: { card: AssistantCard; index: number }) {
  const assistant = useOptionalAssistant();
  if (card.availability === 'unlisted' || card.vod_id <= 0) {
    return <UnlistedCard card={card} />;
  }
  const position = `assistant:${index}`;
  const isAppOnly = card.availability === 'app_only' || card.is_shortplay;
  const meta = [card.vod_year, card.type_name].filter((v): v is string => Boolean(v && v.trim())).join(' · ');
  const score = card.vod_score && Number(card.vod_score) > 0 ? card.vod_score : '';
  const { imgRef, cover, showImage, onError, onLoad } = useCoverImage(card.vod_pic, card.vod_pic_slide ?? undefined);

  return (
    <article className="assistant-msg-in group flex items-center gap-2.5 rounded-panel bg-[var(--sf-assistant-card)] p-2 ring-1 ring-inset ring-[var(--sf-hairline-soft)] transition-all duration-200 hover:bg-[var(--sf-assistant-card-hover)] hover:ring-[var(--sf-hairline)]">
      <Link
        to={isAppOnly ? '/shortplay/$vodId' : '/vod/$id'}
        params={isAppOnly ? { vodId: String(card.vod_id) } : { id: String(card.vod_id) }}
        className="flex min-w-0 flex-1 items-center gap-2.5"
        onClick={() => {
          trackClientEvent({ event: 'vod_card_click', vod_id: card.vod_id, target: 'detail', position });
          assistant?.closeAssistant();
        }}
      >
        <div className="assistant-grid-poster relative shrink-0 overflow-hidden rounded-control bg-raised ring-1 ring-inset ring-[var(--sf-hairline-soft)]">
          {showImage ? (
            <img
              ref={imgRef}
              src={cover}
              alt={card.vod_name}
              loading="lazy"
              decoding="async"
              onLoad={onLoad}
              onError={onError}
              className="size-full object-cover transition-transform duration-300 group-hover:scale-105"
            />
          ) : (
            <CoverFallback />
          )}
          <span className="absolute left-1 top-1 rounded-control bg-scrim px-1 py-0.5 font-mono text-micro font-semibold leading-none text-onimage">
            {String(index).padStart(2, '0')}
          </span>
        </div>

        <div className="flex min-w-0 flex-1 flex-col gap-0.5">
          <h3 className="line-clamp-2 text-kicker font-semibold leading-4 text-primary group-hover:text-accent">
            {card.vod_name}
          </h3>
          <div className="flex flex-wrap items-center gap-1.5 text-micro text-tertiary">
            {score ? (
              <span className="inline-flex items-center gap-0.5 font-mono font-semibold text-gold">
                <Star className="size-2.5" weight="fill" aria-hidden />
                {score}
              </span>
            ) : null}
            {isAppOnly ? (
              <span className="inline-flex items-center gap-0.5 rounded-control bg-accent-soft px-1 py-0.5 text-micro leading-none text-accent">
                App短剧
              </span>
            ) : null}
            {meta ? <span className="truncate">{meta}</span> : null}
          </div>
          {card.reason ? (
            <p className="line-clamp-1 text-micro leading-4 text-secondary">{card.reason}</p>
          ) : null}
        </div>
      </Link>

      {!isAppOnly && card.play_target ? (
        <Link
          to="/play/$id"
          params={{ id: String(card.vod_id) }}
          search={{ sid: String(card.play_target.sid), ep: String(card.play_target.episode) }}
          aria-label={`播放 ${card.vod_name}`}
          className="grid size-8 shrink-0 place-items-center rounded-full bg-[var(--sf-assistant-bubble)] text-primary ring-1 ring-inset ring-[var(--sf-hairline)] transition-all hover:scale-105 hover:bg-accent hover:text-on-accent hover:ring-transparent"
          onClick={(event) => {
            event.stopPropagation();
            trackClientEvent({ event: 'vod_card_click', vod_id: card.vod_id, target: 'play', position });
            assistant?.closeAssistant();
          }}
        >
          <Play className="size-3.5 translate-x-px" weight="fill" aria-hidden />
        </Link>
      ) : (
        <span className="grid size-7 shrink-0 place-items-center text-tertiary" aria-hidden>
          {isAppOnly ? <DeviceMobile className="size-3.5 text-accent" /> : <CaretRight className="size-3.5" />}
        </span>
      )}
    </article>
  );
}

/** 单条命中时的横版聚焦卡。 */
function SpotlightCard({ card, index }: { card: AssistantCard; index: number }) {
  const assistant = useOptionalAssistant();
  if (card.availability === 'unlisted' || card.vod_id <= 0) {
    return <UnlistedCard card={card} />;
  }
  const position = `assistant:${index}`;
  const isAppOnly = card.availability === 'app_only' || card.is_shortplay;
  const meta = [card.vod_year, card.vod_area, card.type_name]
    .filter((v): v is string => Boolean(v && v.trim()))
    .join(' · ');
  const score = card.vod_score && Number(card.vod_score) > 0 ? card.vod_score : '';
  const { imgRef, cover, showImage, onError, onLoad } = useCoverImage(card.vod_pic, card.vod_pic_slide ?? undefined);

  return (
    <article className="assistant-msg-in group flex items-center gap-3 rounded-panel bg-[var(--sf-assistant-card)] p-2.5 ring-1 ring-inset ring-[var(--sf-hairline-soft)] transition-all duration-200 hover:bg-[var(--sf-assistant-card-hover)] hover:ring-[var(--sf-hairline)]">
      <Link
        to={isAppOnly ? '/shortplay/$vodId' : '/vod/$id'}
        params={isAppOnly ? { vodId: String(card.vod_id) } : { id: String(card.vod_id) }}
        className="flex min-w-0 flex-1 items-center gap-3"
        onClick={() => {
          trackClientEvent({ event: 'vod_card_click', vod_id: card.vod_id, target: 'detail', position });
          assistant?.closeAssistant();
        }}
      >
        <div className="assistant-card-poster relative shrink-0 overflow-hidden rounded-card bg-raised ring-1 ring-inset ring-[var(--sf-hairline-soft)]">
          {showImage ? (
            <img
              ref={imgRef}
              src={cover}
              alt={card.vod_name}
              loading="lazy"
              decoding="async"
              onLoad={onLoad}
              onError={onError}
              className="size-full object-cover transition-transform duration-300 group-hover:scale-105"
            />
          ) : (
            <CoverFallback />
          )}
          {score ? (
            <span className="absolute bottom-1 right-1 inline-flex items-center gap-0.5 rounded-control bg-scrim px-1.5 py-0.5 font-mono text-micro font-semibold leading-none text-gold backdrop-blur-sm">
              <Star className="size-2.5" weight="fill" aria-hidden />
              {score}
            </span>
          ) : null}
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-1">
          <div className="flex items-center gap-1.5">
            <h3 className="line-clamp-1 text-body font-semibold text-primary group-hover:text-accent">
              {card.vod_name}
            </h3>
            {isAppOnly ? (
              <span className="shrink-0 rounded-control bg-accent-soft px-1.5 py-0.5 text-micro text-accent">
                App短剧
              </span>
            ) : null}
          </div>
          {meta ? <p className="truncate text-micro text-tertiary">{meta}</p> : null}
          {card.vod_blurb ? <p className="line-clamp-2 text-micro leading-4 text-secondary">{card.vod_blurb}</p> : null}
          {card.reason ? (
            <p className="mt-0.5 line-clamp-2 border-l-2 border-accent/60 pl-2 text-micro leading-4 text-primary/85">
              {card.reason}
            </p>
          ) : null}
        </div>
      </Link>

      {!isAppOnly && card.play_target ? (
        <Link
          to="/play/$id"
          params={{ id: String(card.vod_id) }}
          search={{ sid: String(card.play_target.sid), ep: String(card.play_target.episode) }}
          aria-label={`播放 ${card.vod_name}`}
          className="grid size-11 shrink-0 place-items-center rounded-full bg-[var(--sf-assistant-bubble)] text-primary ring-1 ring-inset ring-[var(--sf-hairline)] transition-all hover:scale-105 hover:bg-accent hover:text-on-accent hover:ring-transparent"
          onClick={(event) => {
            event.stopPropagation();
            trackClientEvent({ event: 'vod_card_click', vod_id: card.vod_id, target: 'play', position });
            assistant?.closeAssistant();
          }}
        >
          <Play className="size-4 translate-x-px" weight="fill" aria-hidden />
        </Link>
      ) : (
        <span className="grid size-8 shrink-0 place-items-center text-tertiary" aria-hidden>
          {isAppOnly ? <DeviceMobile className="size-4 text-accent" /> : <CaretRight className="size-4" />}
        </span>
      )}
    </article>
  );
}

/** 片库未收录推荐卡：展示 AI 补充推荐信息 + 一键「求片收录」上报。 */
function UnlistedCard({ card }: { card: AssistantCard }) {
  const [submitting, setSubmitting] = useState(false);
  const [hits, setHits] = useState<number | null>(null);
  const [failed, setFailed] = useState(false);
  const meta = [card.vod_year, card.vod_area, card.type_name]
    .filter((v): v is string => Boolean(v && v.trim()))
    .join(' · ');

  async function submitWish() {
    if (submitting || hits !== null) return;
    setSubmitting(true);
    setFailed(false);
    try {
      const res = await requestAssistantWishlist({
        vod_name: card.vod_name,
        vod_year: card.vod_year,
        type_name: card.type_name,
      });
      setHits(res.hits);
    } catch {
      setFailed(true);
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <article className="assistant-msg-in col-span-full flex items-center justify-between gap-3 rounded-panel border border-dashed border-[var(--sf-hairline)] bg-[var(--sf-assistant-card)] p-3">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex items-center gap-1.5">
          <span className="inline-flex shrink-0 items-center gap-1 rounded-control bg-[var(--sf-assistant-bubble)] px-1.5 py-0.5 text-micro text-secondary ring-1 ring-inset ring-[var(--sf-hairline-soft)]">
            <FilmSlate className="size-3" aria-hidden />
            片库未收录
          </span>
          <h3 className="truncate text-kicker font-semibold text-primary">{card.vod_name}</h3>
        </div>
        {meta ? <p className="truncate text-micro text-tertiary">{meta}</p> : null}
        {card.reason ? (
          <p className="line-clamp-2 text-micro leading-4 text-secondary">{card.reason}</p>
        ) : null}
      </div>

      <button
        type="button"
        disabled={submitting || hits !== null}
        onClick={() => void submitWish()}
        className={`inline-flex h-8 shrink-0 items-center justify-center gap-1 rounded-control px-3 text-micro font-medium transition-colors ${
          hits !== null
            ? 'bg-accent-soft text-accent'
            : 'bg-[var(--sf-assistant-bubble)] text-primary ring-1 ring-inset ring-[var(--sf-hairline)] hover:bg-accent hover:text-on-accent hover:ring-transparent'
        }`}
      >
        {hits !== null ? (
          <>
            <Check className="size-3.5" aria-hidden />
            已求片（{hits}人）
          </>
        ) : (
          <>
            <BookmarkSimple className="size-3.5" aria-hidden />
            {submitting ? '提交中…' : failed ? '重试求片' : '求片收录'}
          </>
        )}
      </button>
    </article>
  );
}

/** 向后兼容旧导出名。 */
export function AssistantResultCard({ card, index }: { card: AssistantCard; index: number }) {
  return <SpotlightCard card={card} index={index} />;
}
