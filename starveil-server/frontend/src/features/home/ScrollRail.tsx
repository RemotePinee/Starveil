import { useEffect, useRef, useState, type ReactNode } from 'react';
import { CaretLeft, CaretRight } from '@phosphor-icons/react';
import { springScrollBy } from '@/shared/lib/smoothScroll';

type Props = {
  children: ReactNode;
  label: string;
  /** two-row：固定两行、横向翻页；row：单行横滑。 */
  layout?: 'row' | 'two-row';
};

/** 横滑列表的边界箭头：只有溢出时才出现，滚动后按实际方向切换。 */
export function ScrollRail({ children, label, layout = 'row' }: Props) {
  const railRef = useRef<HTMLDivElement>(null);
  const [edges, setEdges] = useState({ left: false, right: false });

  useEffect(() => {
    const rail = railRef.current;
    if (!rail) return;

    const update = () => {
      const max = rail.scrollWidth - rail.clientWidth;
      setEdges({ left: rail.scrollLeft > 2, right: max > 2 && rail.scrollLeft < max - 2 });
    };

    update();
    rail.addEventListener('scroll', update, { passive: true });
    const observer = new ResizeObserver(update);
    observer.observe(rail);
    Array.from(rail.children).forEach((child) => observer.observe(child));
    window.addEventListener('resize', update);
    return () => {
      rail.removeEventListener('scroll', update);
      observer.disconnect();
      window.removeEventListener('resize', update);
    };
  }, [children]);

  const scroll = (direction: -1 | 1) => {
    const rail = railRef.current;
    if (!rail) return;
    springScrollBy(rail, direction * rail.clientWidth * 0.8);
  };

  return (
    <div className="rail-scroll">
      <div
        ref={railRef}
        className={`sf-rail${layout === 'two-row' ? ' sf-rail-two-rows' : ''}`}
        data-edge-left={edges.left ? 'true' : 'false'}
        data-edge-right={edges.right ? 'true' : 'false'}
        role="region"
        aria-label={label}
      >
        {children}
      </div>
      <button
        type="button"
        aria-label="向前翻"
        onClick={() => scroll(-1)}
        className={`rail-arrow rail-arrow-left ${edges.left ? 'is-visible' : ''}`}
      >
        <CaretLeft className="size-5" weight="bold" aria-hidden />
      </button>
      <button
        type="button"
        aria-label="向后翻"
        onClick={() => scroll(1)}
        className={`rail-arrow rail-arrow-right ${edges.right ? 'is-visible' : ''}`}
      >
        <CaretRight className="size-5" weight="bold" aria-hidden />
      </button>
    </div>
  );
}
