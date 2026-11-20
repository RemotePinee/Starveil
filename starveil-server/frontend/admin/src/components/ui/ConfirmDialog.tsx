/**
 * 全局确认弹窗。
 *
 * 替代 window.confirm：原生弹窗是浏览器自绘的，字体、配色、按钮顺序
 * 都跟后台其余部分对不上，而且会挡住整个窗口（连地址栏一起灰掉）。
 *
 * 用法：
 *   const confirm = useConfirm();
 *   if (!(await confirm({ title: '清空死信？', body: '这一步不能撤销。' }))) return;
 *
 * 用 Promise 而不是回调：调用点写起来和 window.confirm 一样是同步语义，
 * 不用为每个删除按钮额外维护一个 pending 状态。
 */
import { createContext, useCallback, useContext, useEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';

export type ConfirmOptions = {
  title: string;
  /** 次要说明，一句话解释后果。 */
  body?: string;
  /** 确认按钮文案，默认「确定」。 */
  okText?: string;
  /** 危险操作（删除、清空）用红色按钮。 */
  danger?: boolean;
};

type Resolver = (ok: boolean) => void;

const ConfirmContext = createContext<((opts: ConfirmOptions) => Promise<boolean>) | null>(null);

export function ConfirmProvider({ children }: { children: React.ReactNode }) {
  const [opts, setOpts] = useState<ConfirmOptions | null>(null);
  const resolver = useRef<Resolver | null>(null);

  const confirm = useCallback((next: ConfirmOptions) => {
    // 上一问还没答就来了下一问：前一个按取消处理，避免 Promise 永远悬着
    resolver.current?.(false);
    setOpts(next);
    return new Promise<boolean>((resolve) => {
      resolver.current = resolve;
    });
  }, []);

  const close = useCallback((ok: boolean) => {
    resolver.current?.(ok);
    resolver.current = null;
    setOpts(null);
  }, []);

  // Esc 取消、Enter 确认：键盘用户不必去够鼠标
  useEffect(() => {
    if (!opts) return;
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') close(false);
      if (e.key === 'Enter') close(true);
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [opts, close]);

  return (
    <ConfirmContext.Provider value={confirm}>
      {children}
      {opts ? createPortal(
        <div
          className="fixed inset-0 z-[60] flex items-center justify-center bg-canvas/70 p-4"
          role="dialog"
          aria-modal="true"
          aria-labelledby="confirm-title"
          onMouseDown={(e) => {
            // 点遮罩取消；点弹窗内部不算
            if (e.target === e.currentTarget) close(false);
          }}
        >
          <div className="w-full max-w-sm rounded-control border border-line/60 bg-tile p-5 shadow-pop">
            <h2 id="confirm-title" className="text-sm font-semibold text-fg">{opts.title}</h2>
            {opts.body ? <p className="mt-2 text-xs leading-relaxed text-fg3">{opts.body}</p> : null}
            <div className="mt-5 flex justify-end gap-2">
              <button type="button" className="btn btn-ghost" onClick={() => close(false)}>
                取消
              </button>
              <button
                type="button"
                className={`btn ${opts.danger ? 'btn-danger' : 'btn-primary'}`}
                onClick={() => close(true)}
              >
                {opts.okText ?? '确定'}
              </button>
            </div>
          </div>
        </div>,
        document.body,
      ) : null}
    </ConfirmContext.Provider>
  );
}

/**
 * 取确认函数。
 *
 * 没套 Provider 时退化成 window.confirm——宁可丑一点，
 * 也不要因为忘了包 Provider 就让删除按钮静默不生效。
 */
export function useConfirm() {
  const ctx = useContext(ConfirmContext);
  return ctx ?? ((opts: ConfirmOptions) => Promise.resolve(
    window.confirm(opts.body ? `${opts.title}\n\n${opts.body}` : opts.title),
  ));
}
