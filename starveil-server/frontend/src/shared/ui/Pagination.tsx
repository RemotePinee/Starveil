import { CaretLeft, CaretRight } from '@phosphor-icons/react';

type Props = {
  page: number;
  totalPages: number;
  onChange: (page: number) => void;
  className?: string;
};

/** 分页：只保留上一页 / 当前 / 下一页，移动端也不会挤成两行。 */
export function Pagination({ page, totalPages, onChange, className }: Props) {
  if (totalPages <= 1) return null;
  return (
    <nav className={className ?? 'mt-12 flex items-center justify-center gap-3'} aria-label="分页">
      <button
        type="button"
        disabled={page <= 1}
        onClick={() => onChange(page - 1)}
        className="pressable inline-flex h-10 items-center gap-1.5 rounded-control bg-surface px-4 text-kicker text-primary transition-colors enabled:hover:bg-raised disabled:opacity-35"
      >
        <CaretLeft className="size-3.5" aria-hidden />
        上一页
      </button>
      <span className="min-w-20 text-center font-mono text-kicker text-secondary">
        {page} / {totalPages}
      </span>
      <button
        type="button"
        disabled={page >= totalPages}
        onClick={() => onChange(page + 1)}
        className="pressable inline-flex h-10 items-center gap-1.5 rounded-control bg-surface px-4 text-kicker text-primary transition-colors enabled:hover:bg-raised disabled:opacity-35"
      >
        下一页
        <CaretRight className="size-3.5" aria-hidden />
      </button>
    </nav>
  );
}
