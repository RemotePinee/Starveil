/**
 * 后台 AI 助手浮层：支持「Agent 智能诊断」与「知识库检索」双模式切换。
 */
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { ArrowRight, BookOpen, BookmarkSimple, Plus, PaperPlaneRight, Robot, X } from '@phosphor-icons/react';
import { createPortal } from 'react-dom';
import {
  askAdminAssistantStream,
  type AdminAssistantMode,
  type AdminAssistantResult,
  type AdminAssistantTurn,
} from '@/features/assistant/admin-assistant-api';
import { AdminMarkdown } from '@/features/assistant/AdminMarkdown';
import { AdminWishlistPanel } from '@/features/assistant/AdminWishlistPanel';

const FOCUSABLE =
  'a[href], button:not([disabled]), input:not([disabled]), select:not([disabled]), textarea:not([disabled]), [tabindex]:not([tabindex="-1"])';

const AGENT_EXAMPLES = [
  '查一下最近采集任务有没有报错',
  '最近用户都在求哪些未收录的片？',
  '当前 AI 助手和短剧配置是什么',
  '怎么配置 CDN 签名与防盗链',
];

const KB_EXAMPLES = ['怎么配置 CDN 签名', '采集队列怎么看', '短剧分类怎么配置', '会员额度规则'];

const ERROR_TEXT = '这次回答没有完成。';

type Message = {
  question: string;
  mode?: AdminAssistantMode;
  result?: AdminAssistantResult;
  pending?: boolean;
  failed?: boolean;
  statusText?: string;
  streamText?: string;
};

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
  const bottomRef = useRef<HTMLDivElement>(null);
  const [tab, setTab] = useState<'agent' | 'kb' | 'wishlist'>('agent');
  const [input, setInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [messages, setMessages] = useState<Message[]>([]);
  const mode: 'agent' | 'kb' = tab === 'kb' ? 'kb' : 'agent';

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

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: busy ? 'auto' : 'smooth', block: 'end' });
  }, [messages, busy]);

  async function send(rawMessage: string) {
    const clean = rawMessage.trim();
    if (!clean || busy) return;
    setBusy(true);
    setInput('');
    const index = messages.length;
    const history: AdminAssistantTurn[] = messages
      .filter((m) => m.result?.answer)
      .slice(-6)
      .flatMap((m) => [
        { role: 'user' as const, content: m.question },
        { role: 'assistant' as const, content: m.result!.answer.slice(0, 400) },
      ]);

    setMessages((prev) => [
      ...prev,
      {
        question: clean,
        mode,
        pending: true,
        statusText: mode === 'kb' ? '正在检索本地知识库…' : '正在分析问题并调度技能…',
        streamText: '',
      },
    ]);
    try {
      const result = await askAdminAssistantStream(clean, {
        mode,
        history,
        onStatus: (step) => {
          setMessages((prev) =>
            prev.map((item, i) => (i === index ? { ...item, statusText: step } : item)),
          );
        },
        onDelta: (delta) => {
          setMessages((prev) =>
            prev.map((item, i) =>
              i === index ? { ...item, streamText: (item.streamText ?? '') + delta } : item,
            ),
          );
        },
      });
      setMessages((prev) =>
        prev.map((item, i) => (i === index ? { question: item.question, mode, result } : item)),
      );
    } catch {
      setMessages((prev) =>
        prev.map((item, i) => (i === index ? { question: item.question, mode, failed: true } : item)),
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

  const examples = mode === 'kb' ? KB_EXAMPLES : AGENT_EXAMPLES;

  return createPortal(
    <>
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
        aria-label="后台 AI 助手"
        className={[
          'fixed flex flex-col overflow-hidden bg-elevated shadow-(--shadow-pop)',
          narrow
            ? 'assistant-dialog-sheet bottom-0 left-0 right-0 h-[min(70dvh,560px)] rounded-t-card'
            : 'assistant-dialog-pop right-6 top-16 h-[72vh] w-[min(440px,calc(100vw-3rem))] rounded-card',
        ].join(' ')}
        style={{ zIndex: 'var(--sf-layer-assistant)' }}
      >
        <div className="flex shrink-0 items-center gap-2 bg-tile/50 px-4 py-3">
          <h2 className="shrink-0 whitespace-nowrap text-sm font-semibold text-fg">运营助手</h2>
          <div className="ml-1 inline-flex shrink-0 items-center rounded-control bg-tile2 p-0.5 text-mini">
            <button
              type="button"
              disabled={busy}
              onClick={() => setTab('agent')}
              className={`inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-control px-2 py-0.5 font-medium transition-colors ${
                tab === 'agent' ? 'bg-lime/20 text-lime' : 'text-fg3 hover:text-fg'
              }`}
            >
              <Robot className="size-3 shrink-0" aria-hidden />
              Agent
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => setTab('kb')}
              className={`inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-control px-2 py-0.5 font-medium transition-colors ${
                tab === 'kb' ? 'bg-lime/20 text-lime' : 'text-fg3 hover:text-fg'
              }`}
            >
              <BookOpen className="size-3 shrink-0" aria-hidden />
              知识库
            </button>
            <button
              type="button"
              disabled={busy}
              onClick={() => setTab('wishlist')}
              className={`inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-control px-2 py-0.5 font-medium transition-colors ${
                tab === 'wishlist' ? 'bg-lime/20 text-lime' : 'text-fg3 hover:text-fg'
              }`}
            >
              <BookmarkSimple className="size-3 shrink-0" aria-hidden />
              求片榜
            </button>
          </div>
          <span className="flex-1" />
          {tab !== 'wishlist' && messages.length > 0 ? (
            <button
              type="button"
              onClick={() => {
                if (!busy) setMessages([]);
              }}
              disabled={busy}
              aria-label="新对话"
              title="新对话"
              className="rounded-control p-1 text-fg3 transition-colors hover:bg-tile2 hover:text-fg disabled:opacity-40"
            >
              <Plus className="size-4" aria-hidden />
            </button>
          ) : null}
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
          {tab === 'wishlist' ? (
            <AdminWishlistPanel />
          ) : messages.length === 0 ? (
            <div className="flex flex-col gap-4 py-1">
              <div className="flex flex-col gap-1.5">
                <p className="text-sm font-semibold text-fg">
                  {mode === 'kb' ? '操作手册直查（知识库模式）' : '智能运维与诊断（Agent 模式）'}
                </p>
                <p className="text-xs leading-5 text-fg3">
                  {mode === 'kb'
                    ? '直接检索内嵌运营手册与配置字典，零模型消耗、秒级响应。'
                    : '可调度站点配置、片库健康、采集队列与未收录求片热榜等只读技能实时排查问题。'}
                </p>
              </div>
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
                {examples.map((example) => (
                  <button
                    key={example}
                    type="button"
                    onClick={() => void send(example)}
                    className="flex items-center justify-between gap-2 rounded-card bg-tile2 px-3 py-2.5 text-left text-xs leading-5 text-fg2 transition-colors hover:bg-tile3 hover:text-fg"
                  >
                    <span className="line-clamp-2">{example}</span>
                    <ArrowRight className="size-3.5 shrink-0 text-fg3" aria-hidden />
                  </button>
                ))}
              </div>
            </div>
          ) : (
            messages.map((item, index) => (
              <div key={index} className="mb-3 flex flex-col gap-1.5">
                <p className="max-w-[85%] self-end rounded-card bg-lime/15 px-3.5 py-2 text-xs leading-5 text-fg">
                  {item.question}
                </p>
                <div className="rounded-card bg-tile px-3.5 py-2.5">
                  {item.pending ? (
                    item.streamText ? (
                      <AdminMarkdown text={item.streamText} streaming />
                    ) : (
                      <span className="text-xs text-fg3">{item.statusText || '正在处理…'}</span>
                    )
                  ) : item.failed ? (
                    <div className="flex flex-col gap-1.5">
                      <p className="text-xs text-tomato">{ERROR_TEXT}</p>
                      <button
                        type="button"
                        onClick={() => void send(item.question)}
                        className="self-start rounded-control bg-tile2 px-2 py-1 text-xs text-fg2 hover:bg-tile3"
                      >
                        重试
                      </button>
                    </div>
                  ) : (
                    <div className="flex flex-col">
                      <div className="mb-1 flex items-center gap-1.5">
                        <span className="rounded-control bg-tile2 px-1.5 py-0.5 text-mini text-fg3">
                          {item.result?.mode === 'kb' ? '知识库' : 'Agent'}
                        </span>
                      </div>
                      <AdminMarkdown text={item.result?.answer ?? ''} />
                      {item.result?.sources?.length ? (
                        <div className="mt-2 flex flex-col gap-1">
                          <p className="text-mini text-fg3">手册参考</p>
                          {item.result.sources.map((source) => (
                            <details
                              key={`${source.title}-${source.section}`}
                              className="rounded-control bg-tile2/70 px-2.5 py-1.5"
                            >
                              <summary className="cursor-pointer text-mini text-fg2">
                                {source.section || source.title}
                              </summary>
                              <p className="mt-1 text-mini leading-4 text-fg3">{source.snippet}</p>
                            </details>
                          ))}
                        </div>
                      ) : null}
                    </div>
                  )}
                </div>
              </div>
            ))
          )}
          <div ref={bottomRef} />
        </div>

        {tab === 'wishlist' ? null : (
          <form onSubmit={submit} className="flex shrink-0 gap-2 bg-tile/50 px-3 py-3">
            <input
              ref={inputRef}
              value={input}
              onChange={(event) => setInput(event.target.value)}
              placeholder={mode === 'kb' ? '搜操作手册…' : '问配置、采集异常、求片热榜…'}
              aria-label="后台助手输入"
              className="ctl min-w-0 flex-1"
              disabled={busy}
            />
            <button
              type="submit"
              className="btn btn-primary"
              style={{
                width: 'var(--sf-control-height)',
                padding: 0,
                borderRadius: 'var(--sf-radius-control)',
              }}
              disabled={busy || !input.trim()}
              aria-label="发送"
            >
              <PaperPlaneRight className="size-4" aria-hidden />
            </button>
          </form>
        )}
      </div>
    </>,
    document.body,
  );
}
