/**
 * SplitHandle：两栏之间的拖拽分隔条（resizer / splitter）。
 *
 * 为什么不用现成库：react-resizable-panels / allotment 都会自己接管
 * 栅格与内联样式，而本项目的列宽是 CSS 变量（--sf-list-width / --sf-side-width），
 * 直接改变量更省事，也不引第三方依赖。
 *
 * 用法：`<SplitHandle target="list" />` 放在两栏之间；
 * 拖动改的是 :root 上的 CSS 变量，所有用该变量的页面一起生效，并记到 localStorage。
 */
import { useEffect, useRef, useState } from 'react';

type Target = 'list' | 'side';

const SPEC: Record<Target, { varName: string; min: number; max: number; key: string }> = {
  list: { varName: '--sf-list-width', min: 280, max: 760, key: 'sf-split-list' },
  side: { varName: '--sf-side-width', min: 280, max: 720, key: 'sf-split-side' },
};

export function SplitHandle({ target }: { target: Target }) {
  const spec = SPEC[target];
  const [dragging, setDragging] = useState(false);
  const startX = useRef(0);
  const startWidth = useRef(0);

  // 恢复上次拖到的宽度：不同页面共用同一组变量，保持一致
  useEffect(() => {
    const saved = Number(localStorage.getItem(spec.key) ?? '');
    if (saved >= spec.min && saved <= spec.max) {
      document.documentElement.style.setProperty(spec.varName, `${saved}px`);
    }
  }, [spec]);

  useEffect(() => {
    if (!dragging) return;
    const onMove = (e: PointerEvent) => {
      // list：拖右 → 左栏变宽；side：拖右 → 右栏变窄，方向相反
      const delta = (e.clientX - startX.current) * (target === 'side' ? -1 : 1);
      const next = Math.min(spec.max, Math.max(spec.min, startWidth.current + delta));
      document.documentElement.style.setProperty(spec.varName, `${next}px`);
    };
    const onUp = () => {
      setDragging(false);
      const current = parseInt(
        getComputedStyle(document.documentElement).getPropertyValue(spec.varName),
        10,
      );
      if (current > 0) localStorage.setItem(spec.key, String(current));
    };
    window.addEventListener('pointermove', onMove);
    window.addEventListener('pointerup', onUp);
    return () => {
      window.removeEventListener('pointermove', onMove);
      window.removeEventListener('pointerup', onUp);
    };
  }, [dragging, spec, target]);

  return (
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label="拖动调整宽度"
      onPointerDown={(e) => {
        startX.current = e.clientX;
        const raw = getComputedStyle(document.documentElement).getPropertyValue(spec.varName);
        startWidth.current = parseInt(raw, 10) || (target === 'list' ? 560 : 380);
        setDragging(true);
      }}
      onDoubleClick={() => {
        document.documentElement.style.removeProperty(spec.varName);
        localStorage.removeItem(spec.key);
      }}
      className={`split-handle ${dragging ? 'is-dragging' : ''}`}
    />
  );
}
