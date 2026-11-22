import type { InputHTMLAttributes, ReactNode } from 'react';
import { cn } from '@/shared/lib/cn';

type Props = InputHTMLAttributes<HTMLInputElement> & {
  label: string;
  icon?: ReactNode;
  hint?: string;
  trailing?: ReactNode;
  wrapperClassName?: string;
  tone?: 'raised' | 'glass';
};

/** 表单字段：标签 + 输入 + 可选尾部按钮；认证页用玻璃底。 */
export function FormField({ label, icon, hint, trailing, className, wrapperClassName, tone = 'raised', ...rest }: Props) {
  return (
    <label className={cn('block', wrapperClassName)}>
      <span className="mb-1 block text-body text-secondary">{label}</span>
      <span
        className={cn(
          'flex items-center gap-2.5 rounded-control px-3.5 transition-colors duration-200',
          tone === 'glass'
            ? 'bg-primary/8 focus-within:bg-primary/12'
            : 'bg-raised focus-within:bg-overlay',
        )}
      >
        {icon ? <span className="shrink-0 text-tertiary">{icon}</span> : null}
        <input
          className={cn(
            'min-w-0 flex-1 bg-transparent py-3 text-body text-primary outline-none placeholder:text-tertiary',
            className,
          )}
          {...rest}
        />
        {trailing}
      </span>
      {hint ? <span className="mt-1.5 block text-micro text-tertiary">{hint}</span> : null}
    </label>
  );
}
