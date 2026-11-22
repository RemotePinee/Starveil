import type { ButtonHTMLAttributes, ReactNode } from 'react';
import { cn } from '@/shared/lib/cn';

type ChipProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  active?: boolean;
  children: ReactNode;
};

/** 筛选 chip：选中态用强调色底，不描边。 */
export function Chip({ active = false, className, children, ...rest }: ChipProps) {
  return (
    <button
      type="button"
      className={cn(
        'pressable h-9 shrink-0 rounded-pill px-4 text-kicker font-medium transition-colors duration-200',
        active
          ? 'bg-accent text-on-accent'
          : 'bg-raised text-secondary hover:bg-overlay hover:text-primary',
        className,
      )}
      aria-pressed={active}
      {...rest}
    >
      {children}
    </button>
  );
}

export function Tag({
  children,
  tone = 'neutral',
  className,
}: {
  children: ReactNode;
  tone?: 'neutral' | 'accent' | 'gold';
  className?: string;
}) {
  const toneClass =
    tone === 'accent'
      ? 'bg-accent text-on-accent'
      : tone === 'gold'
        ? 'bg-gold/18 text-gold'
        : 'bg-scrim text-onimage-soft backdrop-blur';
  return (
    <span
      className={cn(
        'inline-flex h-6 items-center rounded-pill px-2.5 text-micro font-medium tracking-wide',
        toneClass,
        className,
      )}
    >
      {children}
    </span>
  );
}
