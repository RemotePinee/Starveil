import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { VodItem } from '@/shared/api/types';
import type { TrailerBoard } from './api';
import { MediaCard } from '@/shared/ui/MediaCard';
import { SectionHeader } from '@/shared/ui/SectionHeader';
import { ScrollRail } from './ScrollRail';
import './trailer-board.css';

/**
 * 新片预告：两套展示，由后台「预告配置」的模式决定。
 *
 * - matting：素材是已抠好的透明人物图。版式照搬参考站：整块铺底、底部对齐、
 *   四边羽化，人物像从暗背景里浮出来。羽化是纯 CSS 双渐变 mask，
 *   素材只要有透明通道就成立，不需要额外处理。
 * - plain：没有透明素材。用整幅剧照铺底，叠左侧压暗 + 上下渐隐 + 暗角，
 *   让"照片"读作氛围，而不是一张方形图硬贴在卡片里。
 *
 * 窄屏两套都退化成原来的横向卡片轨：814:339 的舞台在手机上会把播放器
 * 与缩略条一起压扁到不可点。
 */
export function TrailerRail({ items, board }: { items: VodItem[]; board?: TrailerBoard }) {
  const [active, setActive] = useState(0);
  if (items.length === 0) return null;
  const safeIndex = Math.min(active, items.length - 1);
  const current = items[safeIndex];
  if (!current) return null;
  const mode = board?.mode === 'matting' ? 'matting' : 'plain';
  const cutouts = board?.cutouts ?? {};

  /** 背景候选：抠图模式优先透明图，没有就回落横版海报（观感降级但不破版）。 */
  const backdropOf = (it: VodItem): string =>
    mode === 'matting'
      ? cutouts[String(it.vod_id)] || it.vod_pic_slide || it.vod_pic
      : it.vod_pic_slide || it.vod_pic;

  return (
    <section className="sf-section page-shell trailer-board">
      <SectionHeader
        title={board?.title?.trim() || '新片预告'}
        subtitle={board?.subtitle?.trim() || '还没上映的新片，先看一支'}
      />

      <div className={`trailer-stage is-${mode}`}>
        {items.map((it, i) => (
          <div
            key={`${it.vod_id}-art`}
            className={`trailer-stage__art${i === safeIndex ? ' is-on' : ''}`}
            style={{ backgroundImage: `url(${backdropOf(it)})` }}
          />
        ))}

        <div className="trailer-stage__head">
          <strong className="trailer-stage__name">{current.vod_name}</strong>
          {current.vod_year ? (
            <span className="trailer-stage__year">（{current.vod_year}上映）</span>
          ) : null}
        </div>

        <div className="trailer-stage__body">
          <Link
            className="trailer-stage__player"
            to="/detail/$vodId"
            params={{ vodId: String(current.vod_id) }}
            aria-label={`查看 ${current.vod_name}`}
          >
            <span className="trailer-stage__play" aria-hidden />
            <span className="trailer-stage__hint">查看详情</span>
          </Link>

          <ol className="trailer-stage__thumbs">
            {items.map((it, i) => (
              <li key={`${it.vod_id}-thumb`}>
                <button
                  type="button"
                  className={i === safeIndex ? 'is-on' : ''}
                  style={{ backgroundImage: `url(${it.vod_pic || it.vod_pic_slide})` }}
                  aria-label={it.vod_name}
                  onClick={() => setActive(i)}
                />
              </li>
            ))}
          </ol>
        </div>
      </div>

      <div className="trailer-board__rail">
        <ScrollRail label="新片预告">
          {items.map((vod) => (
            <MediaCard key={vod.vod_id} vod={vod} />
          ))}
        </ScrollRail>
      </div>
    </section>
  );
}
