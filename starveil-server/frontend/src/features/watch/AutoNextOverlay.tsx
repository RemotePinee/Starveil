import { FastForward, X } from '@phosphor-icons/react';
import { buttonClass } from '@/shared/ui/Button';

type Props = {
  episodeLabel: string;
  secondsLeft: number;
  onPlayNow: () => void;
  onCancel: () => void;
};

/** 播完倒计时浮层：5 秒后自动连播下一集，支持立即切换或取消。 */
export function AutoNextOverlay({ episodeLabel, secondsLeft, onPlayNow, onCancel }: Props) {
  return (
    <div
      role="status"
      aria-live="polite"
      className="absolute inset-x-4 bottom-16 z-30 mx-auto flex max-w-md items-center justify-between gap-4 rounded-panel bg-scrim px-5 py-3.5 text-onimage shadow-[var(--sf-shadow-pop)] backdrop-blur-md"
    >
      <div className="min-w-0">
        <p className="text-micro text-onimage-faint">{secondsLeft} 秒后自动播放下一集</p>
        <p className="mt-0.5 truncate text-body font-medium text-onimage">{episodeLabel}</p>
      </div>
      <div className="flex shrink-0 items-center gap-2">
        <button type="button" onClick={onPlayNow} className={buttonClass('primary', 'sm')}>
          <FastForward className="size-3.5" weight="fill" aria-hidden />
          立即播放
        </button>
        <button
          type="button"
          aria-label="取消自动连播"
          onClick={onCancel}
          className="grid size-8 place-items-center rounded-pill bg-glass text-onimage transition-colors hover:bg-glass-strong"
        >
          <X className="size-4" aria-hidden />
        </button>
      </div>
    </div>
  );
}
