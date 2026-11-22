import { useEffect, useRef, type ReactNode } from 'react';
import { cn } from '@/shared/lib/cn';

type Props = {
  children: ReactNode;
  className?: string;
  delay?: number;
};

/**
 * 区块进场：进入视口后 fadeInUp，只触发一次。
 * 与参考站的 wow fadeInUp 对齐；减少动效偏好下由 CSS 直接关闭。
 */
export function Reveal({ children, className, delay = 0 }: Props) {
  const ref = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const node = ref.current;
    if (!node) return;
    node.classList.add('sf-reveal');
    if (delay > 0) node.style.setProperty('--reveal-delay', `${delay}ms`);

    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (!entry.isIntersecting) continue;
          node.classList.add('is-visible');
          observer.disconnect();
        }
      },
      { threshold: 0.08, rootMargin: '0px 0px -40px 0px' },
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, [delay]);

  return (
    <div ref={ref} className={cn(className)}>
      {children}
    </div>
  );
}
