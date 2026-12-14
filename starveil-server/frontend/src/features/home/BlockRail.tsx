import { Fragment, useCallback, useState, type ReactNode } from 'react';
import { Link } from '@tanstack/react-router';
import { Play, Star } from '@phosphor-icons/react';
import type { HomeBlock, VodItem } from '@/shared/api/types';
import { useStartup } from '@/shared/api/config';
import { FeedAdCard } from '@/shared/ads/FeedAdCard';
import { activeAd, adInterval, shouldInsertFeed } from '@/shared/ads/ad';
import { SectionHeader } from '@/shared/ui/SectionHeader';
import { CoverFallback } from '@/shared/ui/CoverFallback';
import { useCardTilt } from '@/shared/lib/useCardTilt';
import { IMG_FADE_CLASS, useCoverImage } from '@/shared/lib/useCoverImage';
import { ScrollRail } from './ScrollRail';

type CardProps = {
  vod: VodItem;
  priority?: boolean;
  hideOnError?: boolean;
  onImageError?: (vodId: number) => void;
};

/**
 * 首页栏目：由后台 block.layout 决定专属画框与高级策展排版：
 * - grid2（两列）：双子巨幕（全宽大画幅画报，真实简介看点与常驻观影胶囊）
 * - grid3（三列）：三联策展（黄金画幅建筑感网格，分类/品质微标与中心微光图腾）
 * - row（横排/默认）：全景画廊（流光宽幅一体化卡片横滑，内嵌磨砂渐变与元数据）
 */
export function BlockRail({ block, eager = false }: { block: HomeBlock; eager?: boolean }) {
  const [brokenIds, setBrokenIds] = useState<number[]>([]);
  const feedAd = activeAd(useStartup().data?.ads?.sdk_informationflow);
  const feedEvery = feedAd ? adInterval(feedAd) : 0;
  const markBroken = useCallback((id: number) => {
    setBrokenIds((prev) => (prev.includes(id) ? prev : [...prev, id]));
  }, []);

  const visible = block.vods.filter(
    (vod) => Boolean(vod.vod_pic_slide || vod.vod_pic) && !brokenIds.includes(vod.vod_id),
  );
  if (visible.length === 0) return null;

  const layout = block.layout;
  const isDuet = layout === 'grid2';
  const isTriptych = layout === 'grid3';

  const withSlots = (card: (vod: VodItem, index: number) => ReactNode) =>
    visible.map((vod, index) => (
      <Fragment key={`${vod.vod_id}-${index}`}>
        {card(vod, index)}
        {feedAd && shouldInsertFeed(index, feedEvery) ? <FeedAdCard ad={feedAd} variant="landscape" /> : null}
      </Fragment>
    ));

  return (
    <section className="sf-section sf-home-block page-shell">
      <SectionHeader title={block.title} subtitle={block.subtitle} />
      {isDuet ? (
        <div className="sf-block-grid-duet">
          {withSlots((vod, index) => (
            <BlockDuetCard key={vod.vod_id} vod={vod} priority={eager && index < 2} hideOnError onImageError={markBroken} />
          ))}
        </div>
      ) : isTriptych ? (
        <div className="sf-block-grid-triptych">
          {withSlots((vod, index) => (
            <BlockTriptychCard
              key={vod.vod_id}
              vod={vod}
              priority={eager && index < 3}
              hideOnError
              onImageError={markBroken}
            />
          ))}
        </div>
      ) : (
        <ScrollRail label={`${block.title}全景画廊`}>
          {withSlots((vod, index) => (
            <BlockPanoramicCard
              key={vod.vod_id}
              vod={vod}
              priority={eager && index < 3}
              hideOnError
              onImageError={markBroken}
            />
          ))}
        </ScrollRail>
      )}
    </section>
  );
}

/** 格式化真实评分，无评分或为 0 时返回空串，严禁硬编码假分 */
function formatScore(raw?: string): string {
  const n = Number(raw);
  return Number.isFinite(n) && n > 0 ? n.toFixed(1) : '';
}

/** 过滤无意义的简介（如“暂无”） */
function cleanBlurb(blurb?: string): string {
  const s = blurb?.trim() ?? '';
  return s && s !== '暂无' && s !== '暂无简介' ? s : '';
}

/** 形态一：双子巨幕卡片（两列画报级大画幅） */
function BlockDuetCard({ vod, priority = false, hideOnError = false, onImageError }: CardProps) {
  const [hidden, setHidden] = useState(false);
  const { innerRef, tiltProps } = useCardTilt({ tilt: false });
  const { imgRef, cover, showImage, onError, onLoad } = useCoverImage(vod.vod_pic_slide, vod.vod_pic, () => {
    if (hideOnError) setHidden(true);
    onImageError?.(vod.vod_id);
  });
  if (hideOnError && (hidden || (!vod.vod_pic_slide && !vod.vod_pic))) return null;

  const score = formatScore(vod.vod_score);
  const blurb = cleanBlurb(vod.vod_blurb);
  const metaText = [vod.vod_year, vod.type_name, vod.vod_area].filter(Boolean).join(' · ');

  return (
    <article ref={innerRef} {...tiltProps} className="sf-block-card is-duet">
      <Link
        to="/detail/$vodId"
        params={{ vodId: String(vod.vod_id) }}
        state={{
          poster: cover || vod.vod_pic,
          name: vod.vod_name,
          meta: [vod.vod_year, vod.vod_area, vod.type_name, vod.vod_remarks].filter(Boolean),
          blurb: vod.vod_blurb,
        }}
        className="sf-block-link"
        aria-label={vod.vod_name}
      >
        <div className="sf-block-media">
          {showImage ? (
            <img
              ref={imgRef}
              src={cover}
              alt=""
              loading={priority ? 'eager' : 'lazy'}
              decoding="async"
              onLoad={onLoad}
              onError={onError}
              className={`sf-block-img ${IMG_FADE_CLASS}`}
            />
          ) : (
            <CoverFallback />
          )}
          <span className="sf-block-shade" aria-hidden />
        </div>

        <header className="sf-block-header">
          <div className="sf-block-tag-group">
            {vod.type_name ? <span className="sf-block-pill">{vod.type_name}</span> : null}
            {vod.vod_remarks ? <span className="sf-block-pill is-remarks">{vod.vod_remarks}</span> : null}
          </div>
          {score ? (
            <span className="sf-block-pill is-score">
              <Star className="size-3" weight="fill" aria-hidden />
              {score}
            </span>
          ) : null}
        </header>

        <div className="sf-block-body">
          <h3 className="sf-block-title">{vod.vod_name}</h3>
          {blurb ? <p className="sf-block-blurb">{blurb}</p> : null}
          <div className="sf-block-footer">
            <span className="sf-block-meta">{metaText}</span>
            <span className="sf-block-action">
              <Play className="size-3" weight="fill" aria-hidden />
              立即观影
            </span>
          </div>
        </div>
      </Link>
    </article>
  );
}

/** 形态二：三联策展卡片（三列黄金画幅） */
function BlockTriptychCard({ vod, priority = false, hideOnError = false, onImageError }: CardProps) {
  const [hidden, setHidden] = useState(false);
  const { innerRef, tiltProps } = useCardTilt({ tilt: false });
  const { imgRef, cover, showImage, onError, onLoad } = useCoverImage(vod.vod_pic_slide, vod.vod_pic, () => {
    if (hideOnError) setHidden(true);
    onImageError?.(vod.vod_id);
  });
  if (hideOnError && (hidden || (!vod.vod_pic_slide && !vod.vod_pic))) return null;

  const score = formatScore(vod.vod_score);
  const blurb = cleanBlurb(vod.vod_blurb);
  const metaText = [vod.vod_year, vod.type_name].filter(Boolean).join(' · ');

  return (
    <article ref={innerRef} {...tiltProps} className="sf-block-card is-triptych">
      <Link
        to="/detail/$vodId"
        params={{ vodId: String(vod.vod_id) }}
        state={{
          poster: cover || vod.vod_pic,
          name: vod.vod_name,
          meta: [vod.vod_year, vod.vod_area, vod.type_name, vod.vod_remarks].filter(Boolean),
          blurb: vod.vod_blurb,
        }}
        className="sf-block-link"
        aria-label={vod.vod_name}
      >
        <div className="sf-block-media">
          {showImage ? (
            <img
              ref={imgRef}
              src={cover}
              alt=""
              loading={priority ? 'eager' : 'lazy'}
              decoding="async"
              onLoad={onLoad}
              onError={onError}
              className={`sf-block-img ${IMG_FADE_CLASS}`}
            />
          ) : (
            <CoverFallback />
          )}
          <span className="sf-block-shade" aria-hidden />
        </div>

        <header className="sf-block-header">
          <div className="sf-block-tag-group">
            {vod.type_name ? <span className="sf-block-pill">{vod.type_name}</span> : null}
            {vod.vod_remarks ? <span className="sf-block-pill is-remarks">{vod.vod_remarks}</span> : null}
          </div>
          {score ? (
            <span className="sf-block-pill is-score">
              <Star className="size-3" weight="fill" aria-hidden />
              {score}
            </span>
          ) : null}
        </header>

        <span className="sf-block-play-badge" aria-hidden>
          <Play className="size-5" weight="fill" />
        </span>

        <div className="sf-block-body">
          <h3 className="sf-block-title">{vod.vod_name}</h3>
          <p className="sf-block-meta">{blurb || metaText}</p>
        </div>
      </Link>
    </article>
  );
}

/** 形态三：全景长卷横滑卡片（单行流光宽屏，供首页栏目与热度榜复用） */
export function BlockPanoramicCard({ vod, priority = false, hideOnError = false, onImageError }: CardProps) {
  const [hidden, setHidden] = useState(false);
  const { innerRef, tiltProps } = useCardTilt({ tilt: false });
  const { imgRef, cover, showImage, onError, onLoad } = useCoverImage(vod.vod_pic_slide, vod.vod_pic, () => {
    if (hideOnError) setHidden(true);
    onImageError?.(vod.vod_id);
  });
  if (hideOnError && (hidden || (!vod.vod_pic_slide && !vod.vod_pic))) return null;

  const score = formatScore(vod.vod_score);
  const metaText = [vod.vod_year, vod.type_name].filter(Boolean).join(' · ');
  const blurb = cleanBlurb(vod.vod_blurb);

  return (
    <article ref={innerRef} {...tiltProps} className="sf-block-card is-panoramic">
      <Link
        to="/detail/$vodId"
        params={{ vodId: String(vod.vod_id) }}
        state={{
          poster: cover || vod.vod_pic,
          name: vod.vod_name,
          meta: [vod.vod_year, vod.vod_area, vod.type_name, vod.vod_remarks].filter(Boolean),
          blurb: vod.vod_blurb,
        }}
        className="sf-block-link"
        aria-label={vod.vod_name}
      >
        <div className="sf-block-media">
          {showImage ? (
            <img
              ref={imgRef}
              src={cover}
              alt=""
              loading={priority ? 'eager' : 'lazy'}
              decoding="async"
              onLoad={onLoad}
              onError={onError}
              className={`sf-block-img ${IMG_FADE_CLASS}`}
            />
          ) : (
            <CoverFallback />
          )}
          <span className="sf-block-shade" aria-hidden />
        </div>

        <header className="sf-block-header">
          <div className="sf-block-tag-group">
            {vod.type_name ? <span className="sf-block-pill">{vod.type_name}</span> : null}
            {vod.vod_remarks ? <span className="sf-block-pill is-remarks">{vod.vod_remarks}</span> : null}
          </div>
          {score ? (
            <span className="sf-block-pill is-score">
              <Star className="size-3" weight="fill" aria-hidden />
              {score}
            </span>
          ) : null}
        </header>

        <span className="sf-block-play-badge" aria-hidden>
          <Play className="size-4" weight="fill" />
        </span>

        <div className="sf-block-body">
          <h3 className="sf-block-title">{vod.vod_name}</h3>
          <p className="sf-block-meta">{metaText || blurb}</p>
        </div>
      </Link>
    </article>
  );
}
