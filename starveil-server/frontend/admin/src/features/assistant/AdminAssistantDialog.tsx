/**
 * 后台 AI 助手浮层：锚定右上角的对话框（不是独立页面）。
 *
 * 按 Ui设计 最终稿的数值实现：
 * - 宽 420（380–460 区间），高 70vh，`bg-elevated` + `rounded-card` + `shadow-pop`；
 * - 进 180ms / 出 120ms，`opacity + translateY(6px)`，只动 transform/opacity；
 * - 窄屏改底部抽屉，无遮罩、不锁背景滚动（后台场景要能边看设置边问）；
 * - 层级用 `--sf-layer-assistant`（导航 dropdown 之上、Modal 之下）。
 *
 * 与 Modal 联动：监听 `app:modal-open` 自动关闭，不改 Modal 全局 API。
 */
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { PaperPlaneRight, Sparkle, X } from '@phosphor-icons/react';
import { createPortal } from 'react-dom';
import { askAdminAssistant, type AdminAssistantResult } from '@/features/assistant/admin-assistant-api';

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

/** 示例问题：点击即发送。 */
const EXAMPLES = ['怎么配置 CDN 签名', '采集队列怎么看'];

/** 文案逐字取自 Ui设计 稿，不要改写。 */
const LOADING_TEXT = '正在整理相关配置与帮助文档…';
const EMPTY_TEXT = '没有找到相关说明。请补充功能名称或具体操作。';
const ERROR_TEXT = '这次回答没有完成。';

type Message = { question: string; result?: AdminAssistantResult; pending?: boolean; failed?: boolean };

/** 窄屏判定：<640px 用底部抽屉。 */
function useIsNarrow(): boolean {
  const [narrow, setNarrow] = useState(
    () => typeof window !== 'undefined' && window.matchMedia('(max-width: 639px)').matches,
  );
  useEffect(() => {
    const mq = window.matchMedia('(max-width: 639px)');
    const onChange = () => setNarrow(mq.matches);
    mq.addEventListener('change', onChange);
    return () => mq.removeEventListener('change', onChange);
  }, []);
  return narrow;
}

export function AdminAssistantDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const narrow = useIsNarrow();
  const panelRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const restoreRef = useRef<HTMLElement | null>(null);
  const [input, setInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [messages, setMessages] = useState<Message[]>([]);

  // 与 Modal 联动：Modal 打开时自动关闭浮层（轻量事件，不改 Modal API）
  useEffect(() => {
    const onModalOpen = () => onClose();
    document.addEventListener('app:modal-open', onModalOpen);
    return () => document.removeEventListener('app:modal-open', onModalOpen);
  }, [onClose]);

  useEffect(() => {
    if (!open) return;
    const previous = document.activeElement;
    restoreRef.current = previous instanceof HTMLElement ? previous : null;
    inputRef.current?.focus();

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        onClose();
        return;
      }
      if (event.key !== 'Tab' || !panelRef.current) return;
      const items = Array.from(panelRef.current.querySelectorAll<HTMLElement>(FOCUSABLE));
      if (items.length === 0) return;
      const first = items[0]!;
      const last = items[items.length - 1]!;
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    };

    document.addEventListener('keydown', onKeyDown);
    return () => {
      document.removeEventListener('keydown', onKeyDown);
      restoreRef.current?.focus();
    };
  }, [open, onClose]);

  async function send(message: string) {
    if (!message.trim() || busy) return;
    setBusy(true);
    setInput('');
    const index = messages.length;
    setMessages((prev) => [...prev, { question: message.trim(), pending: true }]);
    try {
      const result = await askAdminAssistant(message.trim());
      setMessages((prev) =>
        prev.map((item, i) => (i === index ? { question: item.question, result } : item)),
      );
    } catch {
      // 与当前问题相关的错误留在消息区（带重试）；Toast 只留给无关的系统提示
      setMessages((prev) =>
        prev.map((item, i) => (i === index ? { question: item.question, failed: true } : item)),
      );
    } finally {
      setBusy(false);
    }
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    void send(input);
  }

  if (!open) return null;

  return createPortal(
    <>
      {/* 桌面轻遮罩可点关闭；窄屏抽屉不遮罩（后台要能边看设置边问） */}
      {!narrow ? (
        <div
          className="assistant-scrim fixed inset-0 bg-scrim/40"
          aria-hidden
          onClick={onClose}
        />
      ) : null}
      <div
        ref={panelRef}
        role="dialog"
        aria-modal={!narrow}
        aria-label="AI 助手"
        className={[
          'fixed flex flex-col overflow-hidden bg-elevated shadow-(--shadow-pop)',
          narrow
            ? 'assistant-dialog-sheet bottom-0 left-0 right-0 h-[min(70dvh,560px)] rounded-t-card'
            : 'assistant-dialog-pop right-6 top-16 h-[70vh] w-[min(420px,calc(100vw-3rem))] rounded-card',
        ].join(' ')}
        style={{ zIndex: 'var(--sf-layer-assistant)' }}
      >
        <div className="flex shrink-0 items-center gap-2 border-b border-line px-4 py-3">
          <Sparkle className="size-4 text-lime" aria-hidden />
          <h2 className="text-sm font-semibold text-fg">AI 助手</h2>
          <span className="flex-1" />
          <button
            type="button"
            onClick={onClose}
            aria-label="关闭助手"
            className="rounded-control p-1 text-fg3 transition-colors hover:bg-tile2 hover:text-fg"
          >
            <X className="size-4" aria-hidden />
          </button>
        </div>

        <div className="min-h-0 flex-1 overflow-y-auto px-4 py-3">
          {messages.length === 0 ? (
            <div className="flex flex-col gap-2">
              <p className="text-xs text-fg3">{EMPTY_TEXT}</p>
              <div className="flex flex-wrap gap-2">
                {EXAMPLES.map((example) => (
                  <button
                    key={example}
                    type="button"
                    onClick={() => void send(example)}
                    className="rounded-pill bg-tile2 px-3 py-1.5 text-xs text-fg2 transition-colors hover:bg-tile3 hover:text-fg"
                  >
                    {example}
                  </button>
                ))}
              </div>
            </div>
          ) : (
            messages.map((item, index) => (
              <div key={index} className="mb-3 flex flex-col gap-1.5">
                <p className="self-end rounded-control bg-tile2 px-3 py-1.5 text-xs text-fg">
                  {item.question}
                </p>
                <div className="rounded-control bg-surface px-3 py-2">
                  {item.pending ? (
                    <span className="text-xs text-fg3">{LOADING_TEXT}</span>
                  ) : item.failed ? (
                    <div className="flex flex-col gap-1.5">
                      <p className="text-xs text-danger">{ERROR_TEXT}</p>
                      <button
                        type="button"
                        onClick={() => void send(item.question)}
                        className="self-start rounded-control bg-tile2 px-2 py-1 text-xs text-fg2 hover:bg-tile3"
                      >
                        重试
                      </button>
                    </div>
                  ) : (
                    <p className="whitespace-pre-wrap text-xs leading-5 text-fg2">
                      {item.result?.answer}
                    </p>
                  )}
                </div>
              </div>
            ))
          )}
        </div>

        <form onSubmit={submit} className="flex shrink-0 gap-2 border-t border-line px-3 py-2.5">
          <input
            ref={inputRef}
            value={input}
            onChange={(event) => setInput(event.target.value)}
            placeholder="问助手…"
            aria-label="后台助手输入"
            className="ctl min-w-0 flex-1"
            disabled={busy}
          />
          <button
            type="submit"
            className="btn btn-primary btn-sm"
            disabled={busy || !input.trim()}
            aria-label="发送"
          >
            <PaperPlaneRight className="size-4" aria-hidden />
          </button>
        </form>
      </div>
    </>,
    document.body,
  );
}
