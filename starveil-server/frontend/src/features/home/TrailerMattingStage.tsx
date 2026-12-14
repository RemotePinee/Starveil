import { useCallback, useEffect, useRef, useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { VodItem } from '@/shared/api/types';
import { TrailerMiniPlayer } from './TrailerMiniPlayer';
import { isWideCutout, scrollStripToCenter, wrapIndex } from './trailerModel';

type Props = {
  title: string;
  list: VodItem[];
  active: number;
  cutouts: Record<string, string>;
  onSelect: (index: number) => void;
  onItemBroken?: (vodId: number) => void;
};

/** 5 格居中循环窗口需要的槽位偏移（-4..+4 确保向左/右跨 2 格滑动时边缘不露空）。 */
const LOOP_OFFSETS = [-4, -3, -2, -1, 0, 1, 2, 3, 4] as const;

/**
 * 透明主视觉模式：1:1 复刻 crs84e.com 首页「新片预告」板块（去掉未实现的预约按钮）。
 *
 * 布局与比例：
 * - 外层完全沿用首页统一的 .sf-section 垂直间距，透明氛围层向外自然溢出融进页面背景；
 * - 标题行：29px 区块名 + 20px「片名（年份上映）」，底对齐并对齐标准行高基线；
 * - 左 54.8572% 16:9 视频框 + 右侧透明主视觉（支持 1750×650 宽幅合成透明图，也兼容人物单图抠图）；
 * - 右下角 5 张居中循环缩略条（>=5 部开启 30%–70% 两侧渐隐聚焦，<5 部居中平铺）。
 */
export function TrailerMattingStage({ title, list, active, cutouts, onSelect, onItemBroken }: Props) {
  const current = list[active];
  const sectionRef = useRef<HTMLElement>(null);
  const [nearView, setNearView] = useState(false);
  const [loadedIndices, setLoadedIndices] = useState<number[]>([active]);
  const [wideFlags, setWideFlags] = useState<Record<number, boolean>>({});
  const [failedCutouts, setFailedCutouts] = useState<number[]>([]);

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

  // 仅当板块接近视口时，按当前及已激活项探测透明主视觉宽高比，避免首屏抢占 Hero 带宽。
  useEffect(() => {
    if (!nearView) return;
    let cancelled = false;
    for (const idx of loadedIndices) {
      const item = list[idx];
      if (!item) continue;
      const url = cutouts[String(item.vod_id)];
      if (!url || wideFlags[item.vod_id] !== undefined) continue;
      const img = new Image();
      img.onload = () => {
        if (cancelled || !img.naturalWidth || !img.naturalHeight) return;
        const wide = isWideCutout(img.naturalWidth, img.naturalHeight);
        setWideFlags((prev) => (prev[item.vod_id] === wide ? prev : { ...prev, [item.vod_id]: wide }));
      };
      img.onerror = () => {
        if (cancelled) return;
        setFailedCutouts((prev) => (prev.includes(item.vod_id) ? prev : [...prev, item.vod_id]));
        if (!item.vod_pic_slide && !item.vod_pic) onItemBroken?.(item.vod_id);
      };
      img.src = url;
    }
    return () => {
      cancelled = true;
    };
  }, [nearView, loadedIndices, list, cutouts, wideFlags, onItemBroken]);

  if (!current) return null;

  return (
    <section ref={sectionRef} className="sf-section page-shell trailer-board is-matting">
      <div className="trailer-crs">
        {list.map((item, index) => {
          const shouldMountMedia = nearView && (index === active || loadedIndices.includes(index));
          if (!shouldMountMedia) return null;
          const cutoutUrl = failedCutouts.includes(item.vod_id) ? '' : cutouts[String(item.vod_id)] || '';
          const fallbackUrl = item.vod_pic_slide || item.vod_pic || '';
          const isWideBanner = Boolean(cutoutUrl) && wideFlags[item.vod_id] === true;

          return (
            <div
              key={item.vod_id}
              className={`trailer-crs__bg${index === active ? ' is-active' : ''}`}
              aria-hidden
            >
              {isWideBanner ? (
                <div
                  className="trailer-crs__bg-wide"
                  style={{ backgroundImage: `url(${cutoutUrl})` }}
                />
              ) : (
                <>
                  {fallbackUrl ? (
                    <div
                      className="trailer-crs__bg-ambient"
                      style={{ backgroundImage: `url(${fallbackUrl})` }}
                    />
                  ) : null}
                  {cutoutUrl ? (
                    <img
                      src={cutoutUrl}
                      alt=""
                      className="trailer-crs__bg-subject"
                      loading={index === active ? 'eager' : 'lazy'}
                      onError={() =>
                        setFailedCutouts((prev) => (prev.includes(item.vod_id) ? prev : [...prev, item.vod_id]))
                      }
                    />
                  ) : fallbackUrl ? (
                    <div
                      className="trailer-crs__bg-fallback"
                      style={{ backgroundImage: `url(${fallbackUrl})` }}
                    />
                  ) : null}
                </>
              )}
            </div>
          );
        })}

        <h2 className="trailer-crs__title">
          <span>{title}</span>
          <Link
            to="/detail/$vodId"
            params={{ vodId: String(current.vod_id) }}
            className="trailer-crs__movie"
          >
            {current.vod_name}
            {current.vod_year ? `（${current.vod_year}上映）` : ''}
          </Link>
        </h2>

        <div className="trailer-crs__flex">
          <div className="trailer-crs__left">
            <div className="trailer-crs__player">
              <TrailerMiniPlayer
                vod={current}
                poster={current.vod_pic_slide || current.vod_pic}
                barVariant="crs"
                onEnded={() => {
                  if (list.length > 1) onSelect(wrapIndex(active + 1, list.length));
                }}
              />
            </div>
          </div>

          <div className="trailer-crs__right">
            <div className="trailer-crs__right-content">
              <div className="trailer-crs__spacer" aria-hidden />
              <CrsThumbStrip list={list} active={active} onSelect={onSelect} onItemBroken={onItemBroken} />
            </div>
          </div>
        </div>
      </div>
    </section>
  );
}

function CrsThumbStrip({
  list,
  active,
  onSelect,
  onItemBroken,
}: {
  list: VodItem[];
  active: number;
  onSelect: (index: number) => void;
  onItemBroken?: (vodId: number) => void;
}) {
  const n = list.length;
  const [shift, setShift] = useState(0);
  const [animate, setAnimate] = useState(true);
  const wheelLock = useRef(0);
  const stripRef = useRef<HTMLDivElement>(null);

  // 用一帧先锁到点击项原先所在的位置，再开动画滑回正中（0）
  const jumpTo = useCallback(
    (delta: number) => {
      if (delta === 0 || n === 0) return;
      const next = wrapIndex(active + delta, n);
      setAnimate(false);
      setShift(delta);
      onSelect(next);
    },
    [active, n, onSelect],
  );

  useEffect(() => {
    if (animate) return;
    const frame = window.requestAnimationFrame(() => {
      setAnimate(true);
      setShift(0);
    });
    return () => window.cancelAnimationFrame(frame);
  }, [animate]);

  // 不足 5 部时也仅在缩略条容器内横向居中滚动，避免连带外层页面自动下滑
  useEffect(() => {
    const el = stripRef.current;
    if (!el || n >= 5) return;
    scrollStripToCenter(el, active);
  }, [active, n]);

  // 鼠标滚轮转横向滚动/切换（non-passive 才能拦截纵向页面滚动）
  useEffect(() => {
    const el = stripRef.current;
    if (!el || n < 2) return;
    const onWheel = (e: WheelEvent) => {
      const delta = Math.abs(e.deltaY) >= Math.abs(e.deltaX) ? e.deltaY : e.deltaX;
      if (Math.abs(delta) < 4) return;
      // 不足 5 部但横向溢出时，优先丝滑横滚容器；否则直接滚轮切下一部
      if (n < 5 && el.scrollWidth > el.clientWidth + 1) {
        const before = el.scrollLeft;
        el.scrollLeft += delta;
        if (el.scrollLeft !== before) e.preventDefault();
        return;
      }
      e.preventDefault();
      const now = Date.now();
      if (now - wheelLock.current < 200) return;
      wheelLock.current = now;
      if (n >= 5) jumpTo(delta > 0 ? 1 : -1);
      else onSelect(wrapIndex(active + (delta > 0 ? 1 : -1), n));
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, [active, jumpTo, n, onSelect]);

  // 不足 5 部时走 `.trailer-list-fix`：不循环、不加两边透明蒙版，避免少数项被蒙版抹淡
  if (n < 5) {
    return (
      <div ref={stripRef} className="trailer-crs__thumbs-fix">
        {list.map((item, idx) => (
          <button
            key={item.vod_id}
            type="button"
            className={`trailer-crs__item${idx === active ? ' is-active' : ''}`}
            aria-label={item.vod_name}
            aria-current={idx === active}
            onClick={() => onSelect(idx)}
          >
            <img
              src={item.vod_pic_slide || item.vod_pic}
              alt=""
              loading="lazy"
              onLoad={(event) => {
                if (event.currentTarget.naturalWidth === 0) onItemBroken?.(item.vod_id);
              }}
              onError={() => onItemBroken?.(item.vod_id)}
            />
          </button>
        ))}
      </div>
    );
  }

  return (
    <div ref={stripRef} className="trailer-crs__thumbs">
      <div
        className="trailer-crs__track"
        style={
          {
            '--crs-shift': shift,
            transition: animate ? 'transform 320ms cubic-bezier(0.22, 1, 0.36, 1)' : 'none',
          } as React.CSSProperties
        }
      >
        {LOOP_OFFSETS.map((offset) => {
          const idx = wrapIndex(active + offset, n);
          const item = list[idx]!;
          const isCenter = offset === 0;
          return (
            <button
              key={offset}
              type="button"
              className={`trailer-crs__item${isCenter ? ' is-active' : ''}`}
              aria-label={item.vod_name}
              aria-current={isCenter}
              onClick={() => {
                if (offset !== 0) jumpTo(offset);
              }}
            >
              <img
                src={item.vod_pic_slide || item.vod_pic}
                alt=""
                loading="lazy"
                onLoad={(event) => {
                  if (event.currentTarget.naturalWidth === 0) onItemBroken?.(item.vod_id);
                }}
                onError={() => onItemBroken?.(item.vod_id)}
              />
            </button>
          );
        })}
      </div>
    </div>
  );
}
