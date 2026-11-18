/**
 * 全局悬浮提示。
 *
 * 右下角堆叠，按类型区分样式，3.2 秒后自己淡出。
 *
 * 为什么不再让页面内联一行：
 *   `{error ? <p>…</p> : null}` 会插进布局里，出现时整块内容往下跳一格，
 *   消失时又跳回去；长错误还会把侧栏撑开。这类反馈本来就该浮起来、然后消失。
 *
 * 用法：
 *   const toast = useToast();
 *   toast.error('保存失败，请重试');
 *   toast.success('已保存');
 *   toast.info('已加入队列');
 *   toast.warn('有 2 条未绑定分类');
 */
import { createContext, useCallback, useContext, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

export type ToastKind = 'success' | 'error' | 'warn' | 'info';

type Item = { id: number; kind: ToastKind; text: string };

type ToastApi = {
  success: (text: string) => void;
  error: (text: string) => void;
  warn: (text: string) => void;
  info: (text: string) => void;
  dismiss: (id: number) => void;
};

const ToastContext = createContext<ToastApi | null>(null);

/** 各类型的描边与图标：四色区分，但不铺满底色，避免整屏红黄绿。 */
const STYLE: Record<ToastKind, { box: string; icon: string; glyph: string }> = {
  success: { box: 'border-success/50 bg-tile text-fg', icon: 'text-success', glyph: '✓' },
  error: { box: 'border-tomato/60 bg-tile text-fg', icon: 'text-tomato', glyph: '!' },
  warn: { box: 'border-warn/60 bg-tile text-fg', icon: 'text-warn', glyph: '▲' },
  info: { box: 'border-line bg-tile text-fg2', icon: 'text-fg3', glyph: 'i' },
};

const LIFETIME = 3200;

export function ToastHost({ children }: { children: React.ReactNode }) {
  const [items, setItems] = useState<Item[]>([]);
  const seq = useRef(0);
  // 定时器登记在这里：手动关掉时也要 clear，否则会对着已移除的 id 再 setState 一次
  const timers = useRef(new Map<number, number>());

  const dismiss = useCallback((id: number) => {
    const t = timers.current.get(id);
    if (t) {
      window.clearTimeout(t);
      timers.current.delete(id);
    }
    setItems((list) => list.filter((x) => x.id !== id));
  }, []);

  const push = useCallback((kind: ToastKind, text: string) => {
    if (!text) return;
    seq.current += 1;
    const id = seq.current;
    // 最多留 4 条：再多会从屏幕顶上冒出去，而且旧提示本来也没人看
    setItems((list) => [...list.slice(-3), { id, kind, text }]);
    timers.current.set(id, window.setTimeout(() => dismiss(id), LIFETIME));
  }, [dismiss]);

  const api = useMemo<ToastApi>(() => ({
    success: (t) => push('success', t),
    error: (t) => push('error', t),
    warn: (t) => push('warn', t),
    info: (t) => push('info', t),
    dismiss,
  }), [push, dismiss]);

  return (
    <ToastContext.Provider value={api}>
      {children}
      {createPortal(
        <div
          className="pointer-events-none fixed right-4 bottom-4 z-50 flex w-full max-w-sm flex-col items-end gap-2"
          role="status"
          aria-live="polite"
        >
          {items.map((it) => {
            const st = STYLE[it.kind];
            return (
              <div
                key={it.id}
                className={`pointer-events-auto flex w-full items-start gap-2 rounded-control border px-3 py-2 shadow-pop ${st.box}`}
              >
                <span className={`mt-px shrink-0 font-mono text-xs font-bold ${st.icon}`}>{st.glyph}</span>
                <span className="min-w-0 flex-1 text-xs break-words">{it.text}</span>
                <button
                  type="button"
                  className="shrink-0 text-fg3 hover:text-fg"
                  aria-label="关闭提示"
                  onClick={() => dismiss(it.id)}
                >
                  ×
                </button>
              </div>
            );
          })}
        </div>,
        document.body,
      )}
    </ToastContext.Provider>
  );
}

/**
 * 取提示 API。
 *
 * 没套 Provider 时退化成 console：静默丢掉会让「点了没反应」变得无从排查，
 * 至少控制台里有一条。
 *
 * 这四个 console 是这条兜底的唯一实现，不是遗留调试语句：
 * oxlint 的 no-console 在这里按行放行，改回静默等于把排查线索删掉。
 */
export function useToast(): ToastApi {
  const ctx = useContext(ToastContext);
  return ctx ?? {
    // oxlint-disable-next-line no-console -- 没套 Provider 时的兜底（见上方注释）
    success: (t) => console.info('[toast]', t),
    // oxlint-disable-next-line no-console -- 同上
    error: (t) => console.error('[toast]', t),
    // oxlint-disable-next-line no-console -- 同上
    warn: (t) => console.warn('[toast]', t),
    // oxlint-disable-next-line no-console -- 同上
    info: (t) => console.info('[toast]', t),
    dismiss: () => undefined,
  };
}

/**
 * 兼容旧调用点：`<Toast text={notice} />`。
 *
 * 老页面把它挂在树的任意位置，现在改成推送到全局队列；
 * 保留这个导出是为了不必一次性改完所有页面，且不会出现两条提示。
 */
export function Toast({ text, kind = 'info' }: { text: string; kind?: ToastKind }) {
  const toast = useToast();
  const last = useRef('');
  if (text && text !== last.current) {
    last.current = text;
    // 渲染期直接调会触发 React 警告，推到微任务里
    queueMicrotask(() => toast[kind](text));
  }
  return null;
}
