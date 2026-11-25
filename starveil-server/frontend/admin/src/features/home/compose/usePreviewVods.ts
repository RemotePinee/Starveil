import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { api } from '@/lib/api';
import type { PreviewVod } from '../PhonePreview';
import type { Row } from './model';

type VodSearchRow = {
  vod_id: number;
  vod_name: string;
  vod_pic?: string;
  vod_pic_slide?: string;
  vod_year?: string;
  type_name?: string;
  vod_blurb?: string;
  vod_remarks?: string;
  vod_score?: string;
};

function toPreviewVod(v: VodSearchRow): PreviewVod {
  return {
    id: v.vod_id,
    name: v.vod_name,
    pic: v.vod_pic,
    slide: v.vod_pic_slide,
    year: v.vod_year,
    typeName: v.type_name,
    blurb: v.vod_blurb,
    remarks: v.vod_remarks,
    score: v.vod_score,
  };
}

/**
 * 把内容组里的 vod_ids 换成真实影片（一次批量取回）。
 *
 * 返回的 preview 只读当前 rows；remember 用于把搜索结果的片名/封面先塞进缓存，
 * 让「加入」成功后本轮渲染就有内容，而不是等下一次批量请求；
 * 当 compose query 重新拉取（refreshTick 变化）时也会刷新已有 id，确保改完影片信息可实时同步。
 */
export function usePreviewVods(blocks: Row[], refreshTick = 0) {
  const [cache, setCache] = useState<Record<number, PreviewVod>>({});
  const lastTick = useRef(refreshTick);
  const ids = useMemo(() => {
    const all = blocks.flatMap((b) => (Array.isArray(b.vod_ids) ? (b.vod_ids as number[]) : []));
    return [...new Set(all.map(Number))].slice(0, 60);
  }, [blocks]);

  useEffect(() => {
    const tickChanged = refreshTick !== lastTick.current;
    lastTick.current = refreshTick;
    const targetIds = tickChanged ? ids : ids.filter((id) => !cache[id]);
    if (targetIds.length === 0) return;
    void api
      .get<{ list: VodSearchRow[] }>(`vods?ids=${targetIds.join(',')}&limit=60`)
      .then((res) => {
        setCache((prev) => {
          const next = { ...prev };
          for (const v of res.list ?? []) {
            next[v.vod_id] = toPreviewVod(v);
          }
          return next;
        });
      })
      // 预览缺图不影响保存：这里静默跳过，页面上仍有片名占位
      .catch(() => undefined);
  }, [ids, cache, refreshTick]);

  /** 搜索结果的片名/封面先塞进缓存，加入后预览立即有内容，不用等二次请求。 */
  const remember = useCallback((vod: PreviewVod) => {
    setCache((prev) => (prev[vod.id] ? prev : { ...prev, [vod.id]: vod }));
  }, []);

  const preview = useCallback(
    (list: Row[]): PreviewVod[] => {
      const first = list[0];
      const vodIDs = Array.isArray(first?.vod_ids) ? (first.vod_ids as number[]) : [];
      return vodIDs.map((id) => cache[Number(id)] ?? { id: Number(id), name: `#${id}` });
    },
    [cache],
  );

  return { preview, remember };
}
