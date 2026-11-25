import { useLayoutEffect, useRef, useState, type ReactNode } from 'react';
import { cn } from '@/shared/lib/cn';

type Props = {
  children: ReactNode;
  className?: string;
  delay?: number;
};

/**
 * 区块进场：提前 80px 触发轻量位移渐显；已进入视口首屏时直接呈现，动效结束释放合成层。
 */
export function Reveal({ children, className, delay = 0 }: Props) {
  const ref = useRef<HTMLDivElement>(null);
  const [visible, setVisible] = useState(false);
  const [animating, setAnimating] = useState(false);

  useLayoutEffect(() => {
    const node = ref.current;
    if (!node) return;

    const reduced =
      typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    const rect = node.getBoundingClientRect();
    // 已在首屏或返回页面时处于视口上方的内容直接立显，避免滞后补动画
    if (reduced || rect.top <= window.innerHeight - 12) {
      setVisible(true);
      return;
    }

    let frame = 0;
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (!entry.isIntersecting) continue;
          setAnimating(true);
          frame = window.requestAnimationFrame(() => setVisible(true));
          observer.disconnect();
          break;
        }
      },
      { threshold: 0.02, rootMargin: '0px 0px -12px 0px' },
    );
    observer.observe(node);
    return () => {
      observer.disconnect();
      if (frame) window.cancelAnimationFrame(frame);
    };
  }, []);

  return (
    <div
      ref={ref}
      style={delay > 0 ? ({ '--reveal-delay': `${delay}ms` } as React.CSSProperties) : undefined}
      onTransitionEnd={(event) => {
        if (event.target === event.currentTarget && event.propertyName === 'transform') {
          setAnimating(false);
        }
      }}
      className={cn('sf-reveal', animating && 'is-animating', visible && 'is-visible', className)}
    >
      {children}
    </div>
  );
}
