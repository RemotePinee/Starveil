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
 *
 * 外观：实底 elevated（不透底）+ 1px 细描边 + 轻阴影，靠文字长度自然收宽，
 * 只在左端放一枚语义色图标与右侧关闭按钮，克制、不抢主工作台视线。
 */
import { CheckCircle, Info, Warning, WarningOctagon, X } from '@phosphor-icons/react';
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
  /** 一次性清空：登录成功时用它丢掉上一个会话残留的失效提示。 */
  clear: () => void;
};

const ToastContext = createContext<ToastApi | null>(null);

/**
 * 各类型的外观：只有一枚图标着色，其余全部中性。
 *
 * 上一版加了左侧色条 + 描边 + 文字符号，四种颜色各画一道边，堆在右下角像四个
 * 小号报错框。现在整块只有一个深色面板 + 一枚着色图标：区分类型靠图标与它的颜色，
 * 信息靠一行 13px 文本，关掉靠一个 hover 才亮的小叉。
 */
const STYLE: Record<ToastKind, { icon: string; Icon: typeof CheckCircle }> = {
  success: { icon: 'text-success', Icon: CheckCircle },
  error: { icon: 'text-tomato', Icon: WarningOctagon },
  warn: { icon: 'text-warn', Icon: Warning },
  info: { icon: 'text-fg2', Icon: Info },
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

  /** 清空全部：连同定时器一起清，否则已移除的 id 还会再 setState 一次。 */
  const clear = useCallback(() => {
    for (const t of timers.current.values()) window.clearTimeout(t);
    timers.current.clear();
    setItems([]);
  }, []);

  const api = useMemo<ToastApi>(() => ({
    success: (t) => push('success', t),
    error: (t) => push('error', t),
    warn: (t) => push('warn', t),
    info: (t) => push('info', t),
    dismiss,
    clear,
  }), [push, dismiss, clear]);

  return (
    <ToastContext.Provider value={api}>
      {children}
      {createPortal(
        <div
          className="pointer-events-none fixed right-5 bottom-10 z-50 flex max-w-sm flex-col items-end gap-2"
          role="status"
          aria-live="polite"
        >
          {items.map((it) => {
            const st = STYLE[it.kind];
            return (
              <div
                key={it.id}
                className="anim-toast-in pointer-events-auto group flex w-fit min-w-36 max-w-sm items-start gap-2 rounded-card border border-toast-line bg-elevated py-2.5 pr-2 pl-3 shadow-toast"
              >
                <st.Icon size={15} weight="fill" className={`mt-0.5 shrink-0 ${st.icon}`} aria-hidden />
                <span className="min-w-0 text-mini font-medium leading-5 break-words text-fg">
                  {it.text}
                </span>
                <button
                  type="button"
                  className="-my-0.5 ml-1 shrink-0 rounded-control p-1 text-fg3 opacity-45 transition-opacity hover:bg-soft hover:text-fg focus-visible:opacity-100 group-hover:opacity-100"
                  aria-label="关闭提示"
                  onClick={() => dismiss(it.id)}
                >
                  <X size={11} weight="bold" aria-hidden />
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
    clear: () => undefined,
  };
}

