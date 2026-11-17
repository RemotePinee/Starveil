import { useEffect, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { api } from '@/lib/api';

type FooterData = { pending: number | null; queued: number | null; dead: number | null };

/**
 * 取底部状态条要的两个真实指标。
 *
 * 任一接口失败就把该项置 null，界面直接不显示——原来这里写死
 * 「采集 3 / 待审 63 / P95 38MS」，是三个没人维护的假数字，
 * 每天看着它的人会以为后台真的在跑。
 */
async function fetchFooter(): Promise<FooterData> {
  // 每分钟一轮，不是用户操作：静默，不让顶部进度条动
  const opts = { silent: true };
  const [overview, queue] = await Promise.allSettled([
    api.get<{ pending_review: number }>('overview', undefined, opts),
    api.get<{ enabled: boolean; queued: number; dead: number }>('collect/status', undefined, opts),
  ]);
  return {
    pending: overview.status === 'fulfilled' ? Number(overview.value.pending_review ?? 0) : null,
    queued: queue.status === 'fulfilled' ? Number(queue.value.queued ?? 0) : null,
    dead: queue.status === 'fulfilled' ? Number(queue.value.dead ?? 0) : null,
  };
}

/**
 * 底部状态条：品牌 / 环境 / 关键计数 / 时间。
 * 与拍板稿一致——等宽小字、宽字距，只在最底部占 18px。
 */
export function FooterStrip() {
  // 时间来自定时器而不是渲染时算一次：原来这个戳会停在"打开页面的那一刻"
  const [now, setNow] = useState(() => new Date());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(new Date()), 30_000);
    return () => window.clearInterval(timer);
  }, []);

  const query = useQuery({
    queryKey: ['footer'],
    queryFn: fetchFooter,
    // 状态条只做参考：失败不重试，不弹错，缺项就不显示
    retry: false,
    refetchInterval: 60_000,
    // 每分钟自动刷新，不是用户操作：别让它驱动顶部进度条
    meta: { silent: true },
  });
  const data = query.data;

  const stamp = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')} ${String(now.getHours()).padStart(2, '0')}:${String(now.getMinutes()).padStart(2, '0')}`;

  return (
    <footer className="flex h-(--sf-footer-height) shrink-0 items-center gap-4 font-mono text-xs font-bold uppercase tracking-widest text-fg3">
      <span>STARVEIL</span>
      <b className="text-fg2">MAIN</b>
      <span>API V1</span>
      <span className="flex-1" />
      {data?.queued !== null && data?.queued !== undefined ? <span>采集排队 {data.queued}</span> : null}
      {data?.pending !== null && data?.pending !== undefined ? <span>待审 {data.pending}</span> : null}
      {data?.dead !== null && data?.dead !== undefined && data.dead > 0 ? (
        <span className="text-tomato">死信 {data.dead}</span>
      ) : null}
      <span>{stamp}</span>
    </footer>
  );
}
