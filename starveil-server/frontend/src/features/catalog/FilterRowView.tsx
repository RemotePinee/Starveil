import { useEffect, useRef, useState } from 'react';
import { CaretLeft, CaretRight } from '@phosphor-icons/react';
import { springScrollBy } from '@/shared/lib/smoothScroll';
import type { FilterKind, FilterRow } from './filters';

type Props = {
  row: FilterRow;
  onPick: (kind: FilterKind, value: string) => void;
};

/**
 * 筛选维度单行横滑条：
 * - 自适应边缘渐隐（仅溢出的一侧渐隐，不再盲目把右侧全部淡掉）
 * - 桌面端溢出时提供悬停左右箭头平滑滚动（springScrollBy）
 * - 选中项变化时仅在容器内水平对齐，绝不触发外层页面纵向跳动
 */
export function FilterRowView({ row, onPick }: Props) {
  const scrollerRef = useRef<HTMLDivElement>(null);
  const mountedRef = useRef(false);
  const [edges, setEdges] = useState({ left: false, right: false });

  useEffect(() => {
    const el = scrollerRef.current;
    if (!el) return;

    const updateEdges = () => {
      const max = el.scrollWidth - el.clientWidth;
      setEdges({
        left: el.scrollLeft > 2,
        right: max > 2 && el.scrollLeft < max - 2,
      });
    };

    updateEdges();
    el.addEventListener('scroll', updateEdges, { passive: true });
    const observer = new ResizeObserver(updateEdges);
    observer.observe(el);
    window.addEventListener('resize', updateEdges);
    return () => {
      el.removeEventListener('scroll', updateEdges);
      observer.disconnect();
      window.removeEventListener('resize', updateEdges);
    };
  }, [row.options]);

  useEffect(() => {
    const el = scrollerRef.current;
    if (!el) return;
    const active = el.querySelector<HTMLElement>('.sf-filter-chip.is-active');
    if (active) {
      const viewLeft = el.scrollLeft;
      const viewRight = viewLeft + el.clientWidth;
      const chipLeft = active.offsetLeft;
      const chipRight = chipLeft + active.offsetWidth;
      if (chipLeft < viewLeft + 24 || chipRight > viewRight - 24) {
        const targetLeft = Math.max(0, chipLeft - el.clientWidth / 2 + active.offsetWidth / 2);
        el.scrollTo({ left: targetLeft, behavior: mountedRef.current ? 'smooth' : 'auto' });
      }
    }
    mountedRef.current = true;
  }, [row.selected, row.options]);

  const scrollByDir = (dir: -1 | 1) => {
    const el = scrollerRef.current;
    if (!el) return;
    springScrollBy(el, dir * Math.max(220, el.clientWidth * 0.65));
  };

  return (
    <div className="sf-filter-row">
      <span className="sf-filter-label">{row.label}</span>
      <div className="sf-filter-strip">
        <div
          ref={scrollerRef}
          className="sf-filter-options"
          data-edge-left={edges.left ? 'true' : 'false'}
          data-edge-right={edges.right ? 'true' : 'false'}
        >
          {row.options.map((option) => {
            const active = row.selected === option.value;
            return (
              <button
                key={`${row.kind}-${option.value || 'all'}`}
                type="button"
                aria-pressed={active}
                onClick={() => onPick(row.kind, option.value)}
                className={`sf-filter-chip${active ? ' is-active' : ''}`}
              >
                {option.label}
              </button>
            );
          })}
          {row.emptyHint ? <span className="sf-filter-hint">{row.emptyHint}</span> : null}
        </div>
        <button
          type="button"
          aria-label={`向左滑动${row.label}`}
          onClick={() => scrollByDir(-1)}
          className={`sf-filter-arrow is-left${edges.left ? ' is-visible' : ''}`}
        >
          <CaretLeft className="size-3.5" weight="bold" aria-hidden />
        </button>
        <button
          type="button"
          aria-label={`向右滑动${row.label}`}
          onClick={() => scrollByDir(1)}
          className={`sf-filter-arrow is-right${edges.right ? ' is-visible' : ''}`}
        >
          <CaretRight className="size-3.5" weight="bold" aria-hidden />
        </button>
      </div>
    </div>
  );
}
