import { useEffect, useRef } from 'react';

/**
 * 顶部/底部滚动条是原生绘制的，会占用一条不透明槽位；这里隐藏原生滚动条，
 * 用固定定位的透明轨道覆盖在页面之上，只画 6px 胶囊。页面内容因此可以
 * 铺到视口最右侧，海报和 hero 会从滑块后面透出来。
 */
export function FloatingScrollbar() {
  const thumbRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    const thumb = thumbRef.current;
    if (!thumb) return;
    const doc = document.documentElement;
    let frame = 0;

    const update = () => {
      frame = 0;
      const viewport = window.innerHeight;
      const scrollHeight = doc.scrollHeight;
      const scrollable = scrollHeight > viewport + 1;
      const height = Math.max(
        32,
        Math.round(viewport * Math.min(1, viewport / Math.max(1, scrollHeight))),
      );
      const maxTop = Math.max(0, viewport - height);
      const maxScroll = Math.max(1, scrollHeight - viewport);
      const top = scrollable
        ? Math.min(maxTop, Math.round((doc.scrollTop / maxScroll) * maxTop))
        : 0;
      thumb.style.height = `${height}px`;
      thumb.style.transform = `translateY(${top}px)`;
      thumb.style.opacity = scrollable ? '1' : '0';
    };

    const schedule = () => {
      if (frame === 0) frame = window.requestAnimationFrame(update);
    };

    update();
    window.addEventListener('scroll', schedule, { passive: true });
    window.addEventListener('resize', schedule);
    const resizeObserver = new ResizeObserver(schedule);
    resizeObserver.observe(document.body);

    return () => {
      if (frame !== 0) window.cancelAnimationFrame(frame);
      window.removeEventListener('scroll', schedule);
      window.removeEventListener('resize', schedule);
      resizeObserver.disconnect();
    };
  }, []);

  useEffect(() => {
    const thumb = thumbRef.current;
    if (!thumb) return;
    const doc = document.documentElement;

    const onPointerDown = (event: PointerEvent) => {
      if (event.button !== 0) return;
      event.preventDefault();
      const startY = event.clientY;
      const startScroll = doc.scrollTop;
      const maxScroll = Math.max(1, doc.scrollHeight - window.innerHeight);
      const travel = Math.max(1, window.innerHeight - thumb.getBoundingClientRect().height);
      thumb.classList.add('is-dragging');
      document.body.style.userSelect = 'none';

      const onMove = (moveEvent: PointerEvent) => {
        const delta = ((moveEvent.clientY - startY) / travel) * maxScroll;
        doc.scrollTop = Math.min(maxScroll, Math.max(0, startScroll + delta));
      };
      const onUp = () => {
        thumb.classList.remove('is-dragging');
        document.body.style.userSelect = '';
        window.removeEventListener('pointermove', onMove);
        window.removeEventListener('pointerup', onUp);
      };

      window.addEventListener('pointermove', onMove);
      window.addEventListener('pointerup', onUp, { once: true });
    };

    thumb.addEventListener('pointerdown', onPointerDown);
    return () => thumb.removeEventListener('pointerdown', onPointerDown);
  }, []);

  return (
    <div className="floating-scrollbar" aria-hidden="true">
      <div ref={thumbRef} className="floating-scrollbar__thumb" />
    </div>
  );
}
