import { useEffect, useRef, useState } from 'react';
import { SlidersHorizontal, Subtitles } from '@phosphor-icons/react';
import { DanmuPanel } from './DanmuPanel';

export type DanmuConfig = {
  opacity: number;
  speed: number;
  areaStart: number;
  areaEnd: number;
  maskTop: boolean;
  maskScroll: boolean;
  maskBottom: boolean;
  blocked: string[];
};

export const DEFAULT_DANMU_CONFIG: DanmuConfig = {
  opacity: 0.5,
  speed: 50,
  areaStart: 30,
  areaEnd: 80,
  maskTop: true,
  maskScroll: false,
  maskBottom: true,
  blocked: [],
};

type Props = {
  enabled: boolean;
  config: DanmuConfig;
  onToggle: () => void;
  onChange: (patch: Partial<DanmuConfig>) => void;
  onReset: () => void;
};

/** 参考站输入框左侧的两个弹幕入口：设置 + 双“弹”开关。 */
export function DanmuControls({ enabled, config, onToggle, onChange, onReset }: Props) {
  const [open, setOpen] = useState(false);
  const rootRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const close = (event: MouseEvent) => {
      if (!rootRef.current?.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener('mousedown', close);
    return () => document.removeEventListener('mousedown', close);
  }, [open]);

  return (
    <div ref={rootRef} className="relative flex items-center gap-2.5">
      <button
        type="button"
        aria-label="弹幕设置"
        aria-expanded={open}
        onClick={() => setOpen((value) => !value)}
        className="grid size-7 place-items-center text-primary transition-colors hover:text-primary/70"
      >
        <SlidersHorizontal className="size-5" aria-hidden />
      </button>
      <button
        type="button"
        aria-label={enabled ? '关闭弹幕' : '开启弹幕'}
        aria-pressed={enabled}
        onClick={onToggle}
        className="relative grid size-7 place-items-center text-primary transition-colors hover:text-primary/70"
      >
        <Subtitles className="size-5" aria-hidden />
        <span
          className={`absolute right-0 top-0 size-1.5 rounded-pill transition-colors ${
            enabled ? 'bg-danger' : 'bg-primary/30'
          }`}
        />
      </button>
      {open ? (
        <div className="danmu-popover">
          <DanmuPanel config={config} onChange={onChange} onReset={onReset} />
        </div>
      ) : null}
    </div>
  );
}
