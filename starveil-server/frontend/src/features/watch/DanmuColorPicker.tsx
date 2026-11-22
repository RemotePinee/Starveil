import { useEffect, useRef, useState } from 'react';
import { Check, Palette } from '@phosphor-icons/react';

export type DanmuColor = { name: string; token: string };

export const DANMU_COLORS: DanmuColor[] = [
  { name: '白色', token: '--color-onimage' },
  { name: '绿色', token: '--color-danmu-green' },
  { name: '蓝色', token: '--color-danmu-blue' },
  { name: '黄色', token: '--color-danmu-yellow' },
  { name: '橙色', token: '--color-danmu-orange' },
  { name: '粉色', token: '--color-danmu-pink' },
  { name: '红色', token: '--color-danmu-red' },
  { name: '紫色', token: '--color-danmu-purple' },
];

type Props = {
  mode: 0 | 1 | 2;
  color: string;
  onMode: (mode: 0 | 1 | 2) => void;
  onColor: (token: string) => void;
};

const MODES: Array<{ value: 0 | 1 | 2; label: string }> = [
  { value: 1, label: '顶部' },
  { value: 0, label: '滚动' },
  { value: 2, label: '底部' },
];

/** 输入框内的颜色配置：滚动区域 + 8 个弹幕颜色。 */
export function DanmuColorPicker({ mode, color, onMode, onColor }: Props) {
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
    <div ref={rootRef}>
      <button
        type="button"
        aria-label="弹幕颜色与滚动区域"
        aria-expanded={open}
        onClick={() => setOpen((value) => !value)}
        className="grid size-6 place-items-center rounded-pill bg-raised text-primary transition-colors hover:text-primary/70"
      >
        <Palette className="size-3.5" weight="fill" aria-hidden />
      </button>
      {open ? (
        <div className="absolute bottom-10 right-0 z-40 w-80 rounded-card bg-cinema p-4 text-onimage shadow-2xl">
          <p className="text-body text-onimage/60">滚动区域</p>
          <div className="mt-2 flex gap-1">
            {MODES.map((item) => (
              <button
                key={item.value}
                type="button"
                onClick={() => onMode(item.value)}
                className={`h-8 flex-1 rounded-sm text-body transition-colors ${
                  mode === item.value ? 'bg-onimage/15 text-onimage' : 'text-onimage/60 hover:text-onimage'
                }`}
              >
                {item.label}
              </button>
            ))}
          </div>
          <p className="mt-4 text-body text-onimage/60">弹幕颜色</p>
          <div className="mt-2 grid grid-cols-4 gap-2">
            {DANMU_COLORS.map((item) => (
              <button
                key={item.token}
                type="button"
                aria-label={item.name}
                aria-pressed={color === item.token}
                onClick={() => onColor(item.token)}
                className={`grid h-8 place-items-center rounded-sm ${
                  color === item.token ? 'ring-2 ring-onimage ring-offset-2 ring-offset-cinema' : ''
                }`}
                style={{ backgroundColor: `var(${item.token})` }}
              >
                {color === item.token ? <Check className="size-4 text-cinema" aria-hidden /> : null}
              </button>
            ))}
          </div>
        </div>
      ) : null}
    </div>
  );
}

/** 把 CSS token 解析成后端需要的 #RRGGBB。 */
export function resolveDanmuColor(token: string): string {
  return getComputedStyle(document.documentElement).getPropertyValue(token).trim();
}
