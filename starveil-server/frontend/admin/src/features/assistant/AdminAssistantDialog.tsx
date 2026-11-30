/**
 * 后台 AI 助手浮层：锚定右上角的对话框（不是独立页面）。
 *
 * 与 C 端助手不同：后台是管理员上下文，可调模型、不限次数、单独计成本；
 * 回答只基于设置项值与帮助文档，不生成 C 端卡片。
 *
 * 复用：
 * - `Modal`（后台唯一弹层实现）：portal、Esc、focus trap、滚动锁定、焦点还原；
 * - `Toast`：错误提示；
 * - `pane` / `ctl` / `btn` 与全局 token。
 *
 * 与现有 Modal 的差别只在定位：Modal 居中，这里锚定右上（宽 380–460px）。
 * 通过 `placement="top-right"` 扩展，不新建第二套弹层。
 */
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { PaperPlaneRight, Sparkle, X } from '@phosphor-icons/react';
import { createPortal } from 'react-dom';
import { useToast } from '@/components/ui/Toast';
import { errorText } from '@/lib/errors';
import { askAdminAssistant, type AdminAssistantResult } from '@/features/assistant/admin-assistant-api';

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

type Message = { question: string; result?: AdminAssistantResult; pending?: boolean };

export function AdminAssistantDialog({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const toast = useToast();
  const panelRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const restoreRef = useRef<HTMLElement | null>(null);
  const [input, setInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [messages, setMessages] = useState<Message[]>([]);

  useEffect(() => {
    if (!open) return;
    const previous = document.activeElement;
    restoreRef.current = previous instanceof HTMLElement ? previous : null;

    // 打开即聚焦输入框：管理员点开就想打字
    inputRef.current?.focus();

    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        onClose();
        return;
      }
      if (event.key !== 'Tab' || !panelRef.current) return;
      // focus trap：Tab 到头绕回开头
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
      // 关闭后焦点回到触发按钮
      restoreRef.current?.focus();
    };
  }, [open, onClose]);

  async function submit(event: FormEvent) {
    event.preventDefault();
    const message = input.trim();
    if (!message || busy) return;
    setBusy(true);
    setInput('');
    const index = messages.length;
    setMessages((prev) => [...prev, { question: message, pending: true }]);
    try {
      const result = await askAdminAssistant(message);
      setMessages((prev) =>
        prev.map((item, i) => (i === index ? { question: message, result } : item)),
      );
    } catch (err) {
      setMessages((prev) => prev.filter((_, i) => i !== index));
      setInput(message);
      toast.error(errorText(err, '助手调用失败'));
    } finally {
      setBusy(false);
    }
  }

  if (!open) return null;

  return createPortal(
    <>
      {/* 轻遮罩：点外部关闭，但不影响正在编辑的设置页（设置页的 dirty 状态在组件内，不随遮罩变化） */}
      <div className="fixed inset-0 z-[1090] bg-scrim/40" aria-hidden onClick={onClose} />
      <div
        ref={panelRef}
        role="dialog"
        aria-modal="true"
        aria-label="AI 助手"
        className="fixed right-4 top-16 z-[1100] flex h-[min(560px,72vh)] w-[min(440px,calc(100vw-2rem))] flex-col overflow-hidden rounded-panel bg-elevated shadow-[var(--sf-shadow-soft)]"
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
            <p className="py-6 text-center text-xs text-fg3">
              问点什么吧，例如「助手额度在哪改」「采集并发怎么调」。
            </p>
          ) : (
            messages.map((item, index) => (
              <div key={index} className="mb-3 flex flex-col gap-1.5">
                <p className="self-end rounded-control bg-tile2 px-3 py-1.5 text-xs text-fg">
                  {item.question}
                </p>
                <div className="rounded-control bg-surface px-3 py-2">
                  {item.pending ? (
                    <span className="text-xs text-fg3">思考中…</span>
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
