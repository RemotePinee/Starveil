import { useCallback, useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import type { PlaySource, VodDetail, VodItem } from '@/shared/api/types';
import { useTwoRowGrid } from '@/shared/lib/useTwoRowGrid';
import { PosterCard } from '@/shared/ui/PosterCard';

type InfoProps = {
  vodId: number;
  data: VodDetail;
  source?: PlaySource;
  episodeName?: string;
  showScore?: boolean;
};

/** 播放页下方信息：参考站是“标题/元信息/简介”的纵向结构。 */
export function WatchInfo({ vodId, data, source, episodeName, showScore = true }: InfoProps) {
  return (
    <header className="mt-8">
      <div className="flex flex-wrap items-baseline gap-3">
        <h1 className="text-4xl font-semibold leading-10 text-primary">
          <Link to="/detail/$vodId" params={{ vodId: String(vodId) }}>
            {data.vod_name}
          </Link>
        </h1>
        {episodeName ? <h2 className="text-lg text-secondary">{episodeName}</h2> : null}
      </div>
      <div className="mt-4 flex flex-wrap items-center gap-3 text-body text-secondary">
        {showScore && Number(data.vod_score) > 0 ? <span className="text-gold">★ {data.vod_score}</span> : null}
        {[data.vod_year, data.vod_area, data.vod_remarks, source?.show || source?.from]
          .filter(Boolean)
          .map((item) => <span key={item}>{item}</span>)}
        {[data.type_name].filter(Boolean).map((item) => (
          <span key={item} className="rounded-control border border-primary/15 px-2 py-1 text-body text-secondary">
            {item}
          </span>
        ))}
      </div>
      <p className="mt-4 line-clamp-4 max-w-5xl text-body leading-7 text-secondary">
        简介：{data.vod_blurb || '暂无简介。'}
      </p>
    </header>
  );
}

export function RelatedRail({ vodId, related }: { vodId: number; related: VodItem[] }) {
  const [brokenIds, setBrokenIds] = useState<number[]>([]);
  useEffect(() => {
    setBrokenIds([]);
  }, [vodId]);

  const markBroken = useCallback((id: number) => {
    setBrokenIds((prev) => (prev.includes(id) ? prev : [...prev, id]));
  }, []);

  const pool = related.filter(
    (item) => item.vod_id !== vodId && Boolean(item.vod_pic) && !brokenIds.includes(item.vod_id),
  );
  const twoRow = useTwoRowGrid(pool.length);
  const list = pool.slice(0, twoRow.limit);
  if (list.length === 0) return null;

  return (
    <section className="mt-10">
      <div className="flex items-baseline justify-between">
        <h2 className="text-xl font-semibold text-primary">猜你喜欢</h2>
        <Link to="/filter" className="text-micro text-secondary hover:text-primary">更多</Link>
      </div>
      <div className={twoRow.className} style={twoRow.style}>
        {list.map((item) => (
          <PosterCard
            key={item.vod_id}
            vod={item}
            ratio="card"
            hideOnError
            onImageError={markBroken}
            className="w-full"
          />
        ))}
      </div>
    </section>
  );
}
