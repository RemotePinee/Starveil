import type { ReactNode } from 'react';
import { cn } from '@/shared/lib/cn';

type Props = {
  eyebrow?: string;
  title: string;
  lead?: string;
  index?: string;
  actions?: ReactNode;
  className?: string;
};

/** 页面级标题：流媒体式的大标题，不放进卡片里。 */
export function PageHeader({ eyebrow, title, lead, index, actions, className }: Props) {
  return (
    <header className={cn('flex flex-col gap-6 md:flex-row md:items-end md:justify-between', className)}>
      <div className="min-w-0 max-w-3xl">
        {(index || eyebrow) && (
          <div className="flex items-center gap-3">
            {index ? <span className="eyebrow text-accent">{index}</span> : null}
            {eyebrow ? <span className="eyebrow">{eyebrow}</span> : null}
          </div>
        )}
        <h1 className="mt-3 text-heading font-bold leading-tight tracking-tight text-primary">{title}</h1>
        {lead ? <p className="mt-3 max-w-2xl text-body leading-6 text-secondary">{lead}</p> : null}
      </div>
      {actions ? <div className="flex shrink-0 flex-wrap items-center gap-3">{actions}</div> : null}
    </header>
  );
}
