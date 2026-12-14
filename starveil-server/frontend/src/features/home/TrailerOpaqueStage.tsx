import { useEffect, useRef, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { Star } from '@phosphor-icons/react';
import type { VodItem } from '@/shared/api/types';
import { CoverFallback } from '@/shared/ui/CoverFallback';
import { TrailerMiniPlayer } from './TrailerMiniPlayer';
import { cleanBlurb, formatScore, scrollStripToCenter, wrapIndex } from './trailerModel';

type Props = {
  title: string;
  subtitle?: string;
  list: VodItem[];
  active: number;
  onSelect: (index: number) => void;
  onItemBroken?: (vodId: number) => void;
};

/**
 * 不透明展映模式：全幅剧照融幕剧场。
 *
 * - 无外边框、无分割小盒子：整块是一体化的深色影院舞台，右侧剧照自然向左侧融进暗底；
 * - 左侧 55% 为 16:9 预告播放器，右侧上方留给剧照视觉呼吸，下方紧贴片名、简介与单行横版缩略条；
 * - 缩略条支持鼠标滚轮横向滚动，左右两侧带渐隐边缘，选中高亮框画在卡片内部，绝不裁边。
 */
export function TrailerOpaqueStage({ title, subtitle, list, active, onSelect, onItemBroken }: Props) {
  const current = list[active];
  const sectionRef = useRef<HTMLElement>(null);
  const stripRef = useRef<HTMLDivElement>(null);
  const [edges, setEdges] = useState({ left: false, right: false });
  const [nearView, setNearView] = useState(false);
  const [loadedIndices, setLoadedIndices] = useState<number[]>([active]);

  useEffect(() => {
    setLoadedIndices((prev) => (prev.includes(active) ? prev : [...prev, active]));
  }, [active]);

  useEffect(() => {
    const el = sectionRef.current;
    if (!el || nearView) return;
    const io = new IntersectionObserver(
      (entries) => {
        if (!entries[0]?.isIntersecting) return;
        setNearView(true);
        io.disconnect();
      },
      { rootMargin: '300px 0px' },
    );
    io.observe(el);
    return () => io.disconnect();
  }, [nearView]);

  useEffect(() => {
    scrollStripToCenter(stripRef.current, active);
  }, [active]);

  // 监测横向溢出 + 鼠标滚轮转横向滚动（non-passive 才能拦截纵向页面滚动）
  useEffect(() => {
    const strip = stripRef.current;
    if (!strip) return;

    const updateEdges = () => {
      const max = strip.scrollWidth - strip.clientWidth;
      setEdges({
        left: strip.scrollLeft > 2,
        right: max > 2 && strip.scrollLeft < max - 2,
      });
    };

    const onWheel = (e: WheelEvent) => {
      if (strip.scrollWidth <= strip.clientWidth + 1) return;
      const delta = Math.abs(e.deltaY) >= Math.abs(e.deltaX) ? e.deltaY : e.deltaX;
      if (delta === 0) return;
      const before = strip.scrollLeft;
      strip.scrollLeft += delta;
      if (strip.scrollLeft !== before) e.preventDefault();
    };

    updateEdges();
    strip.addEventListener('scroll', updateEdges, { passive: true });
    strip.addEventListener('wheel', onWheel, { passive: false });
    const ro = new ResizeObserver(updateEdges);
    ro.observe(strip);
    return () => {
      strip.removeEventListener('scroll', updateEdges);
      strip.removeEventListener('wheel', onWheel);
      ro.disconnect();
    };
  }, [list.length]);

  if (!current) return null;

  const n = list.length;
  const cover = current.vod_pic_slide || current.vod_pic || '';
  const score = formatScore(current.vod_score);
  const blurb = cleanBlurb(current.vod_blurb);
  const metaParts = [current.vod_year, current.vod_area, current.type_name].filter(Boolean);

  return (
    <section ref={sectionRef} className="sf-section page-shell trailer-board is-opaque">
      <div className="sf-section-head trailer-opaque__head">
        <div>
          <h2 className="sf-section-title">{title}</h2>
          {subtitle ? <p className="sf-section-sub">{subtitle}</p> : null}
        </div>
      </div>

      <div className="trailer-opaque__stage">
        <div className="trailer-opaque__backdrop" aria-hidden>
          {list.map((item, idx) => {
            if (!nearView || (idx !== active && !loadedIndices.includes(idx))) return null;
            const art = item.vod_pic_slide || item.vod_pic || '';
            if (!art) return null;
            return (
              <div
                key={item.vod_id}
                className={`trailer-opaque__art${idx === active ? ' is-active' : ''}`}
                style={{ backgroundImage: `url(${art})` }}
              />
            );
          })}
          <div className="trailer-opaque__scrim" />
        </div>

        <div className="trailer-opaque__content">
          <div className="trailer-opaque__player">
            <TrailerMiniPlayer
              vod={current}
              poster={cover}
              barVariant="crs"
              onEnded={() => {
                if (n > 1) onSelect(wrapIndex(active + 1, n));
              }}
            />
          </div>

          <div className="trailer-opaque__right">
            <div className="trailer-opaque__info">
              <div className="trailer-opaque__meta-row">
                {metaParts.length > 0 ? (
                  <span className="trailer-opaque__meta">{metaParts.join(' · ')}</span>
                ) : null}
                {score ? (
                  <span className="trailer-opaque__score">
                    <Star size={11} weight="fill" aria-hidden />
                    {score}
                  </span>
                ) : null}
              </div>

              <h3 className="trailer-opaque__title">
                <Link to="/detail/$vodId" params={{ vodId: String(current.vod_id) }}>
                  {current.vod_name}
                </Link>
              </h3>

              {blurb ? <p className="trailer-opaque__blurb">{blurb}</p> : null}
            </div>

            {n > 1 ? (
              <div
                ref={stripRef}
                className={`trailer-opaque__thumbs${edges.left ? ' has-left' : ''}${edges.right ? ' has-right' : ''}`}
              >
                {list.map((item, idx) => {
                  const thumb = item.vod_pic_slide || item.vod_pic || '';
                  const isOn = idx === active;
                  return (
                    <button
                      key={item.vod_id}
                      type="button"
                      className={`trailer-opaque__thumb${isOn ? ' is-active' : ''}`}
                      aria-label={item.vod_name}
                      aria-current={isOn}
                      onClick={() => onSelect(idx)}
                    >
                      {thumb ? (
                        <img
                          src={thumb}
                          alt=""
                          loading="lazy"
                          onLoad={(event) => {
                            if (event.currentTarget.naturalWidth === 0) onItemBroken?.(item.vod_id);
                          }}
                          onError={() => onItemBroken?.(item.vod_id)}
                        />
                      ) : (
                        <CoverFallback />
                      )}
                      <span className="trailer-opaque__thumb-shade" aria-hidden />
                      <span className="trailer-opaque__thumb-name">{item.vod_name}</span>
                    </button>
                  );
                })}
              </div>
            ) : null}
          </div>
        </div>
      </div>
    </section>
  );
}
