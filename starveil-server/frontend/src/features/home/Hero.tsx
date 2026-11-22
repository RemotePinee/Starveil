import { useEffect, useMemo, useRef, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import { CaretLeft, CaretRight, Play } from '@phosphor-icons/react';
import { api } from '@/shared/api/client';
import { useSession } from '@/shared/api/auth';
import type { Banner } from '@/shared/api/types';
import { safeExternalHref, vodHref } from '@/shared/lib/format';

type Props = { banners: Banner[] };

function targetOf(banner: Banner): string {
  return banner.vod_id > 0 ? vodHref(banner.vod_id) : safeExternalHref(banner.url) || '/filter';
}

function HeroSlide({
  banner,
  active,
  broken,
  onBreak,
  favorited,
  favoriteBusy,
  loggedIn,
  onFavorite,
}: {
  banner: Banner;
  active: boolean;
  broken: boolean;
  onBreak: () => void;
  favorited: boolean;
  favoriteBusy: boolean;
  loggedIn: boolean;
  onFavorite: () => void;
}) {
  const showImage = Boolean(banner.pic) && !broken;
  const kind = banner.style?.trim();
  const target = targetOf(banner);

  return (
    <div className={`sf-hero-slide${active ? ' is-active' : ''}`} aria-hidden={!active} inert={!active}>
      {showImage ? (
        <img
          src={banner.pic}
          alt=""
          draggable={false}
          fetchPriority={active ? 'high' : 'auto'}
          onError={onBreak}
          className="sf-hero-media"
        />
      ) : (
        <div className="sf-hero-fallback" aria-hidden />
      )}

      <div className="sf-hero-bottom">
        <div className="page-shell">
          <div className="sf-hero-copy">
            <div className="sf-hero-tags">
              <span className="sf-hero-tag">精选推荐</span>
              {kind ? <span className="sf-hero-kind">{kind}</span> : null}
            </div>
            <h1 className="sf-hero-title">{banner.title || '今晚，看点好的'}</h1>
            <p className="sf-hero-desc">{banner.subtitle || '一部好片，留给今晚。'}</p>
            <div className="sf-hero-actions">
              <a href={target} className="sf-hero-btn is-primary">
                <Play weight="fill" className="size-4" aria-hidden />
                播放
              </a>
              <Link to="/rank" className="sf-hero-btn is-secondary">
                前往榜单 ↗
              </Link>
              {banner.vod_id > 0 ? (
                loggedIn ? (
                  <button
                    type="button"
                    className={`sf-hero-btn is-round${favorited ? ' is-active' : ''}`}
                    onClick={onFavorite}
                    disabled={favoriteBusy}
                    aria-label={favorited ? `取消收藏 ${banner.title}` : `收藏 ${banner.title}`}
                    aria-pressed={favorited}
                    title={favorited ? '取消收藏' : '收藏'}
                  >
                    ✱
                  </button>
                ) : (
                  <Link
                    to="/login"
                    search={{ redirect: '/' }}
                    className="sf-hero-btn is-round"
                    aria-label="登录后收藏"
                    title="登录后收藏"
                  >
                    ✱
                  </Link>
                )
              ) : null}
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}

/**
 * 首页 Hero：2:1 全幅剧照 + 底部左侧信息层。
 *
 * 交互与参考站一致：Swiper 式的横向 300ms 滑动、循环、左右圆形按钮、
 * 底部胶囊分页；文字/按钮跟随 slide 横向移动，并在当前页按参考站错峰进场。
 */
export function Hero({ banners }: Props) {
  const total = banners.length;
  const [position, setPosition] = useState(total > 1 ? 1 : 0);
  const [animate, setAnimate] = useState(true);
  const [dragging, setDragging] = useState(false);
  const [dragX, setDragX] = useState(0);
  const [brokenIds, setBrokenIds] = useState<number[]>([]);
  const [favoriteIds, setFavoriteIds] = useState<number[]>([]);
  const [favoriteBusy, setFavoriteBusy] = useState<number | null>(null);
  const dragRef = useRef<{ startX: number; pointerId: number } | null>(null);
  const session = useSession();
  const queryClient = useQueryClient();

  const toggleFavorite = async (banner: Banner) => {
    if (!session.data || banner.vod_id <= 0 || favoriteBusy === banner.vod_id) return;
    const id = banner.vod_id;
    const already = favoriteIds.includes(id);
    setFavoriteBusy(id);
    try {
      if (already) {
        await api.del<null>('v1.user/ulog', { ids: String(id), type: 2 });
        setFavoriteIds((ids) => ids.filter((value) => value !== id));
      } else {
        await api.post<null>('v1.user/ulog', { id });
        setFavoriteIds((ids) => [...ids, id]);
      }
      void queryClient.invalidateQueries({ queryKey: ['account', 'favorites'] });
    } catch {
      // 未登录/网络失败：按钮保持未收藏，不阻断轮播。
    } finally {
      setFavoriteBusy(null);
    }
  };

  const slides = useMemo(
    () => (total > 1 ? [banners[total - 1]!, ...banners, banners[0]!] : banners),
    [banners, total],
  );
  const activeIndex = total > 0 ? (position - 1 + total) % total : 0;

  useEffect(() => {
    // 数据量变化时回到第一张，避免循环克隆下标越界。
    if (total > 0) {
      setAnimate(false);
      setPosition(total > 1 ? 1 : 0);
    }
  }, [total]);

  useEffect(() => {
    if (animate) return;
    const frame = window.requestAnimationFrame(() => setAnimate(true));
    return () => window.cancelAnimationFrame(frame);
  }, [animate]);

  const go = (delta: number) => {
    if (total < 2) return;
    setAnimate(true);
    setPosition((value) => value + delta);
  };

  const onTransitionEnd = (event: React.TransitionEvent<HTMLDivElement>) => {
    if (event.target !== event.currentTarget || event.propertyName !== 'transform') return;
    if (total < 2) return;
    if (position === 0) {
      setAnimate(false);
      setPosition(total);
    } else if (position === total + 1) {
      setAnimate(false);
      setPosition(1);
    }
  };

  const onPointerDown = (event: React.PointerEvent<HTMLDivElement>) => {
    if (total < 2 || event.button !== 0) return;
    // 按钮/链接自己处理点击；不要从它们开始拖拽，否则 pointer capture 会吞掉 click。
    if ((event.target as HTMLElement).closest('a,button')) return;
    dragRef.current = { startX: event.clientX, pointerId: event.pointerId };
    setDragging(true);
    event.currentTarget.setPointerCapture?.(event.pointerId);
  };

  const onPointerMove = (event: React.PointerEvent<HTMLDivElement>) => {
    const drag = dragRef.current;
    if (!drag) return;
    setDragX(event.clientX - drag.startX);
  };

  const finishDrag = () => {
    if (!dragRef.current) return;
    if (dragX <= -50) go(1);
    else if (dragX >= 50) go(-1);
    dragRef.current = null;
    setDragging(false);
    setDragX(0);
  };

  if (total === 0) {
    return (
      <section className="sf-hero">
        <div className="sf-hero-fallback" />
        <div className="sf-hero-bottom">
          <div className="page-shell">
            <div className="sf-hero-copy">
              <div className="sf-hero-tags">
                <span className="sf-hero-tag">精选推荐</span>
              </div>
              <h1 className="sf-hero-title">今晚，看点好的</h1>
              <p className="sf-hero-desc">电影、剧集、短剧与直播，按你的节奏慢慢看。</p>
              <div className="sf-hero-actions">
                <Link to="/filter" className="sf-hero-btn is-primary">
                  <Play weight="fill" className="size-4" aria-hidden />
                  播放
                </Link>
                <Link to="/rank" className="sf-hero-btn is-secondary">
                  看榜单
                </Link>
              </div>
            </div>
          </div>
        </div>
      </section>
    );
  }

  return (
    <section className="sf-hero" aria-roledescription="carousel" aria-label="首页推荐">
      <div
        className={`sf-hero-track${dragging ? ' is-dragging' : ''}`}
        style={{
          transform: `translate3d(calc(-${position * 100}% + ${dragX}px), 0, 0)`,
          transition: dragging || !animate ? 'none' : undefined,
        }}
        onPointerDown={onPointerDown}
        onPointerMove={onPointerMove}
        onPointerUp={finishDrag}
        onPointerCancel={finishDrag}
        onTransitionEnd={onTransitionEnd}
      >
        {slides.map((banner, index) => {
          if (!banner) return null;
          return (
            <HeroSlide
              key={`${banner.id}-${index}`}
              banner={banner}
              active={index === position}
              broken={brokenIds.includes(banner.id)}
              onBreak={() => setBrokenIds((ids) => (ids.includes(banner.id) ? ids : [...ids, banner.id]))}
              favorited={favoriteIds.includes(banner.vod_id)}
              favoriteBusy={favoriteBusy === banner.vod_id}
              loggedIn={Boolean(session.data)}
              onFavorite={() => void toggleFavorite(banner)}
            />
          );
        })}
      </div>

      {total > 1 ? (
        <>
          <button
            type="button"
            className="sf-hero-arrow is-prev"
            onClick={() => go(-1)}
            aria-label="上一张推荐"
          >
            <CaretLeft className="size-5" aria-hidden />
          </button>
          <button
            type="button"
            className="sf-hero-arrow is-next"
            onClick={() => go(1)}
            aria-label="下一张推荐"
          >
            <CaretRight className="size-5" aria-hidden />
          </button>
        </>
      ) : null}

      <div className="sf-hero-dots" aria-label="轮播进度">
        {banners.map((item, index) => (
          <button
            key={item.id}
            type="button"
            className={`sf-hero-dot${index === activeIndex ? ' is-active' : ''}`}
            onClick={() => {
              setAnimate(true);
              setPosition(index + 1);
            }}
            aria-label={`切换到第 ${index + 1} 张推荐`}
            aria-current={index === activeIndex}
          />
        ))}
      </div>
    </section>
  );
}
