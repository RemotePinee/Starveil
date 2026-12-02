import type { ButtonHTMLAttributes, ReactNode } from 'react';
import { cn } from '@/shared/lib/cn';

type Variant = 'primary' | 'secondary' | 'ghost' | 'quiet' | 'contrast';
type Size = 'sm' | 'md' | 'lg';

const VARIANT_CLASS: Record<Variant, string> = {
  primary:
    'bg-accent text-on-accent shadow-[0_10px_30px_var(--color-accent-soft)] hover:opacity-88 disabled:opacity-45 disabled:pointer-events-none',
  secondary: 'bg-raised text-primary hover:bg-overlay disabled:opacity-45 disabled:pointer-events-none',
  ghost: 'bg-transparent text-secondary hover:bg-raised hover:text-primary disabled:opacity-45 disabled:pointer-events-none',
  quiet: 'bg-surface text-secondary hover:bg-raised hover:text-primary disabled:opacity-45 disabled:pointer-events-none',
  contrast: 'bg-onimage text-cinema hover:bg-onimage/90 disabled:opacity-45 disabled:pointer-events-none',
};

const SIZE_CLASS: Record<Size, string> = {
  sm: 'h-9 gap-1.5 px-3.5 text-kicker',
  md: 'h-11 gap-2 px-5 text-body',
  lg: 'h-13 gap-2.5 px-7 text-body',
};

/**
 * 按钮样式只在这里定义。链接需要按钮外观时用 `buttonClass`，
 * 避免每个页面各写一套 padding / hover / focus。
 */
export function buttonClass(variant: Variant = 'primary', size: Size = 'md', className?: string): string {
  return cn(
    'pressable inline-flex shrink-0 items-center justify-center rounded-button font-medium transition-colors duration-200',
    VARIANT_CLASS[variant],
    SIZE_CLASS[size],
    className,
  );
}

type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: Variant;
  size?: Size;
  icon?: ReactNode;
};

export function Button({ variant = 'primary', size = 'md', icon, className, children, ...rest }: ButtonProps) {
  return (
    <button type="button" className={buttonClass(variant, size, className)} {...rest}>
      {icon}
      {children}
    </button>
  );
}
