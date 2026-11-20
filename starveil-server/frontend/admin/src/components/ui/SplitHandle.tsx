/**
 * SplitHandle：两栏/两段之间的拖拽分隔条（splitter / resizer）。
 *
 * 实现用 **Pointer Capture**（W3C 标准做法）：
 * pointerdown 时把指针捕获到分隔条元素上，之后所有 pointermove 都会被
 * 重定向到这个元素，直到 pointerup 自动释放。这样：
 *   - 不依赖 document 级监听，也不依赖 React state → effect 的时机；
 *   - 指针移出手柄 11px 宽的区域仍然继续拖动（拖到屏幕边也不会丢）；
 *   - 不会误触发页面其它元素的 hover/点击。
 *
 * 尺寸存在 CSS 变量里（--sf-list-width / --sf-side-width / --sf-bind-h），
 * 所有使用该变量的页面一起生效；拖完写 localStorage，双击恢复默认。
 */
import { useEffect, useRef, useState } from 'react';

type Target = 'list' | 'side' | 'bind';

const SPEC: Record<Target, { varName: string; min: number; max: number; key: string; base: number }> = {
  list: { varName: '--sf-list-width', min: 280, max: 760, key: 'sf-split-list', base: 560 },
  side: { varName: '--sf-side-width', min: 280, max: 720, key: 'sf-split-side', base: 380 },
  bind: { varName: '--sf-bind-h', min: 140, max: 720, key: 'sf-split-bind', base: 320 },
};

export function SplitHandle({
  target,
  orientation = 'col',
}: {
  target: Target;
  orientation?: 'col' | 'row';
}) {
  const spec = SPEC[target];
  const horizontal = orientation === 'row';
  const boxRef = useRef<HTMLDivElement>(null);
  const start = useRef({ pos: 0, size: 0 });
  const [dragging, setDragging] = useState(false);

  // 恢复上次拖到的尺寸；bind 还要把「已拖过」的标记打到 html 上
  useEffect(() => {
    const saved = Number(localStorage.getItem(spec.key) ?? '');
    if (saved >= spec.min && saved <= spec.max) {
      document.documentElement.style.setProperty(spec.varName, `${saved}px`);
      if (target === 'bind') document.documentElement.dataset.splitBind = 'on';
    }
  }, [spec, target]);

  /** 把高亮条移到指针处（横向看 x，纵向看 y）。 */
  function followPointer(clientX: number, clientY: number) {
    const el = boxRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    if (horizontal) {
      el.style.setProperty('--split-x', `${Math.max(0, Math.min(rect.width - 44, clientX - rect.left - 22))}px`);
    } else {
      el.style.setProperty('--split-y', `${Math.max(0, Math.min(rect.height - 44, clientY - rect.top - 22))}px`);
    }
  }

  function apply(clientX: number, clientY: number) {
    // list 拖右变宽；side 与横向分隔条方向相反
    const invert = target === 'side' || horizontal;
    const delta = (horizontal ? clientY - start.current.pos : clientX - start.current.pos) * (invert ? -1 : 1);
    const next = Math.min(spec.max, Math.max(spec.min, start.current.size + delta));
    document.documentElement.style.setProperty(spec.varName, `${next}px`);
    followPointer(clientX, clientY);
  }

  function persist() {
    setDragging(false);
    const now = parseInt(getComputedStyle(document.documentElement).getPropertyValue(spec.varName), 10);
    if (now > 0) localStorage.setItem(spec.key, String(now));
  }

  return (
    <div
      ref={boxRef}
      role="separator"
      aria-orientation={horizontal ? 'horizontal' : 'vertical'}
      aria-label={horizontal ? '拖动调整高度，双击恢复默认' : '拖动调整宽度，双击恢复默认'}
      onPointerDown={(e) => {
        e.preventDefault();
        /*
         * 先记起始状态再捕获：setPointerCapture 在个别环境（合成事件、
         * 拆装后的 iframe）会抛 NotFoundError，抛出去会把后面的初始化一起跳过，
         * 表现就是"按下去没反应"。捕获只是锦上添花，失败不影响拖动。
         */
        const raw = getComputedStyle(document.documentElement).getPropertyValue(spec.varName);
        start.current = {
          pos: horizontal ? e.clientY : e.clientX,
          size: parseInt(raw, 10) || spec.base,
        };
        try {
          e.currentTarget.setPointerCapture(e.pointerId);
        } catch {
          // 拿不到捕获时仍靠元素自身的 pointermove 工作
        }
        followPointer(e.clientX, e.clientY);
        setDragging(true);
      }}
      onPointerMove={(e) => {
        if (!dragging) {
          followPointer(e.clientX, e.clientY);
          return;
        }
        apply(e.clientX, e.clientY);
      }}
      onPointerUp={persist}
      onPointerCancel={persist}
      onDoubleClick={() => {
        document.documentElement.style.removeProperty(spec.varName);
        localStorage.removeItem(spec.key);
      }}
      className={`split-handle ${horizontal ? 'is-row' : ''} ${dragging ? 'is-dragging' : ''}`}
    />
  );
}
