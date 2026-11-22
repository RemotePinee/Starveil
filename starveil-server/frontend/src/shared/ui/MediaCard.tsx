import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { VodItem } from '@/shared/api/types';
import { cn } from '@/shared/lib/cn';
import { useCardTilt } from '@/shared/lib/useCardTilt';
import { useCardPress } from '@/shared/lib/useCardPress';
import { CoverFallback } from './CoverFallback';

type Props = {
  vod: VodItem;
  className?: string;
  priority?: boolean;
};

/**
 * 参考站影片卡：16:9 画框 + 底部状态 + 右侧评分 + 卡下标题。
 * 3D 阻尼倾斜与光斑由 useCardTilt 驱动，触屏不启用。
 */
export function MediaCard({ vod, className, priority = false }: Props) {
  const [broken, setBroken] = useState(false);
  // 横图挂了退回竖图，不要直接掉到占位图：横卡上竖图裁一裁还能看，占位图是纯灰块。
  const [slideBroken, setSlideBroken] = useState(false);
  const { innerRef, tiltProps } = useCardTilt();
  const { cardRef, pressProps } = useCardPress();
  /*
   * 横卡取图：横版海报优先（vod_pic_slide）。
   *
   * 这条是全站横卡的唯一取图规则——编辑精选、热度榜、首页栏目横排、
   * 后台没配卡片位时的自动切片都走 MediaCard，改这里一次，它们全部生效。
   * 不要在任何调用点自己拼 vod_pic，那样切片和配置卡片会取到不同的图。
   */
  const cover = !slideBroken && vod.vod_pic_slide ? vod.vod_pic_slide : vod.vod_pic;
  const showImage = Boolean(cover) && !broken;
  const score = vod.vod_score && Number(vod.vod_score) > 0 ? vod.vod_score : '';

  return (
    <div ref={cardRef} {...pressProps} className={cn('sf-card', className)}>
      <Link
        to="/detail/$vodId"
        params={{ vodId: String(vod.vod_id) }}
        className="sf-card-link"
        aria-label={vod.vod_name}
        title={vod.vod_name}
        {...tiltProps}
      >
        <div ref={innerRef} className="sf-card-inner">
          <div className="sf-card-media">
            {showImage ? (
              <img
                src={cover}
                alt=""
                loading={priority ? 'eager' : 'lazy'}
                fetchPriority={priority ? 'high' : 'auto'}
                decoding="async"
                onError={() => {
                  // 先降级到竖图，竖图也挂了才交给 CoverFallback
                  if (!slideBroken && vod.vod_pic_slide) setSlideBroken(true);
                  else setBroken(true);
                }}
                className="sf-card-img"
              />
            ) : (
              <CoverFallback />
            )}
            <span className="sf-card-shade" aria-hidden />
            {score ? <span className="sf-card-score">{score}</span> : null}
            {vod.vod_remarks ? <span className="sf-card-remarks">{vod.vod_remarks}</span> : null}
          </div>
        </div>
        <span className="sf-card-title">{vod.vod_name}</span>
      </Link>
    </div>
  );
}
