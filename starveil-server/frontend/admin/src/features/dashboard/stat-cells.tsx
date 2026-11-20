import type { ReactNode } from 'react';
import { BigNumber, Kicker } from '@/components/bento/Tile';
import { IconFilm, IconReceipt, IconWallet } from '@/components/icons';

/** 三个关键指标的取值，两种形态共用一份，改一处就够。 */
export type StatData = {
  vodTotal: number;
  episodes: number;
  pending: number;
  amountToday: number;
  orderToday: number;
};

type StatRow = {
  label: string;
  value: string;
  unit?: string;
  note: string;
  /** 数字转警示色：待审核大于 0 时强调 */
  danger: boolean;
  /** 窄屏卡片右下角的水印图标 */
  icon: ReactNode;
};

/**
 * 三个关键指标：窄屏是三块带底色的横排卡片，宽屏是地球底下那排紧凑读数。
 *
 * 两种形态由调用方用 JS 媒体查询二选一，**不在同一个元素上写 hidden + xl:**。
 * Tailwind 4 把自定义断点生成的 @media 整组排在基础工具类之前，
 * 同特异性下靠后的 hidden 永远胜出，元素会一直 display:none。
 */
export function StatCells({ data, compact }: { data: StatData; compact: boolean }) {
  const rows: StatRow[] = [
    {
      label: '在架影片',
      value: String(data.vodTotal),
      unit: '部',
      note: `${data.episodes} 集`,
      danger: false,
      icon: <IconFilm className="pointer-events-none absolute -right-2 -bottom-2 h-14 w-14 text-fg3 opacity-10" />,
    },
    {
      label: '待审核',
      value: String(data.pending),
      unit: '条',
      note: '评论与留言',
      danger: data.pending > 0,
      icon: <IconReceipt className="pointer-events-none absolute -right-2 -bottom-2 h-14 w-14 text-tomato opacity-10" />,
    },
    {
      label: '今日收入',
      value: `¥${data.amountToday.toFixed(2)}`,
      note: `${data.orderToday} 笔已支付`,
      danger: false,
      icon: <IconWallet className="pointer-events-none absolute -right-2 -bottom-2 h-14 w-14 text-lime opacity-15" />,
    },
  ];

  if (compact) {
    return (
      <div className="mt-2 grid shrink-0 grid-cols-3 gap-3 border-t border-line/60 pt-2">
        {rows.map((row) => (
          <div key={row.label}>
            <div className="font-mono text-kicker tracking-widest text-fg3">{row.label}</div>
            <div className="mt-1 flex items-baseline gap-1">
              <span
                className={`font-sans text-lg font-bold leading-none tabular ${row.danger ? 'text-tomato' : ''}`}
              >
                {row.value}
              </span>
              {row.unit ? <span className="font-mono text-kicker text-fg3">{row.unit}</span> : null}
            </div>
            <div className="mt-0.5 font-mono text-kicker text-fg3/70">{row.note}</div>
          </div>
        ))}
      </div>
    );
  }

  return (
    <div className="grid min-h-0 flex-1 grid-cols-3 gap-[var(--sf-space-2)]">
      {rows.map((row) => (
        <div
          key={row.label}
          className="relative flex flex-1 flex-col justify-center gap-1 overflow-hidden rounded-control bg-tile2 px-3 py-2"
        >
          {row.icon}
          <Kicker dot={row.danger ? 'tomato' : undefined}>{row.label}</Kicker>
          <BigNumber value={row.value} unit={row.unit} size="sm" tone={row.danger ? 'danger' : 'plain'} />
          <div className="font-mono text-xs font-semibold text-fg3">{row.note}</div>
        </div>
      ))}
    </div>
  );
}
