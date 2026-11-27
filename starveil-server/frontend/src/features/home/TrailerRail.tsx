import { useCallback, useState } from 'react';
import type { VodItem } from '@/shared/api/types';
import type { TrailerBoard } from './api';
import { TrailerMattingStage } from './TrailerMattingStage';
import { TrailerOpaqueStage } from './TrailerOpaqueStage';
import './trailer-board.css';
import './trailer-opaque.css';

/**
 * Web 首页「新片预告」模块。
 *
 * 后台两种展示模式各司其职：
 * - matting（透明主视觉模式）：由运营上传透明主视觉铺在舞台层，左 16:9 播放框 + 右下居中循环缩略条；
 * - plain（不透明展映模式）：模糊氛围底图 + 左侧视频 + 右侧影片档案与胶片选片条。
 * 所有预告均过滤缺图与加载失败的条目，确保首页绝不露出坏图占位。
 */
export function TrailerRail({ items, board }: { items: VodItem[]; board?: TrailerBoard }) {
  const [active, setActive] = useState(0);
  const [brokenIds, setBrokenIds] = useState<number[]>([]);
  const markBroken = useCallback((id: number) => {
    setBrokenIds((prev) => (prev.includes(id) ? prev : [...prev, id]));
  }, []);

  const cutouts = board?.cutouts ?? {};
  const rawList = board?.vods?.length ? board.vods : items;
  const list = rawList.filter(
    (item) =>
      (Boolean(item.vod_pic_slide || item.vod_pic) || Boolean(cutouts[String(item.vod_id)])) &&
      !brokenIds.includes(item.vod_id),
  );
  const safeIndex = Math.min(active, Math.max(0, list.length - 1));
  if (list.length === 0) return null;

  const title = board?.title?.trim() || '新片预告';
  const subtitle = board?.subtitle?.trim() || undefined;
  const isMatting = board?.mode === 'matting';

  if (isMatting) {
    return (
      <TrailerMattingStage
        title={title}
        list={list}
        active={safeIndex}
        cutouts={cutouts}
        onSelect={setActive}
        onItemBroken={markBroken}
      />
    );
  }

  return (
    <TrailerOpaqueStage
      title={title}
      subtitle={subtitle}
      list={list}
      active={safeIndex}
      onSelect={setActive}
      onItemBroken={markBroken}
    />
  );
}
