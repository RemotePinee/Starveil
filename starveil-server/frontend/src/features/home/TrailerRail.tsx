import { useState } from 'react';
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
 * - matting（透明主视觉模式）：1:1 复刻 crs84e.com 首页新片预告板块（无预约按钮），
 *   由运营上传透明主视觉 PNG 铺在舞台层，左 16:9 播放框 + 右下居中循环缩略条。
 * - plain（不透明展映模式）：专为普通剧照/海报设计的「影院特映台」，
 *   以模糊氛围底图 + 左侧视频 + 右侧影片档案与胶片选片条呈现。
 */
export function TrailerRail({ items, board }: { items: VodItem[]; board?: TrailerBoard }) {
  const [active, setActive] = useState(0);

  const list = board?.vods?.length ? board.vods : items;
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
        cutouts={board?.cutouts ?? {}}
        onSelect={setActive}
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
    />
  );
}
