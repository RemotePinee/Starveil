/**
 * AI 找片面板：桌面右下浮层 / 移动端底部抽屉。
 *
 * 会话状态托管在 `assistantSession` 内存存储，关闭面板或点击播放跳转页面时保留上下文并优雅退场，
 * 仅点击「新对话」或手动刷新浏览器才重置。
 */
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { PaperPlaneRight, Plus, Stop } from '@phosphor-icons/react';
import brandLogo from '@/assets/starveil-mark-transparent.png';
import { Dialog } from '@/shared/ui/Dialog';
import {
  resetAssistantSession,
  sendAssistantMessage,
  stopAssistantStream,
  useAssistantSession,
} from './assistantSession';
import { AssistantEmptyState, AssistantTurnView } from './AssistantTurnView';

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

export function AssistantPanel({
  open,
  closing = false,
  onClose,
}: {
  open: boolean;
  closing?: boolean;
  onClose: () => void;
}) {
  const narrow = useIsNarrow();
  const [input, setInput] = useState('');
  const { turns, busy } = useAssistantSession();
  const bottomRef = useRef<HTMLDivElement>(null);

  // 流式输出与卡片到达时平滑跟随到底部
  const latestTurn = turns[turns.length - 1];
  const latestLen = latestTurn?.answer.length ?? 0;
  const latestCards = latestTurn?.cards.length ?? 0;
  useEffect(() => {
    if (turns.length === 0) return;
    bottomRef.current?.scrollIntoView({ behavior: busy ? 'auto' : 'smooth', block: 'end' });
  }, [turns.length, latestLen, latestCards, busy]);

  function submit(event: FormEvent) {
    event.preventDefault();
    if (busy) {
      stopAssistantStream();
      return;
    }
    const message = input;
    setInput('');
    void sendAssistantMessage(message);
  }

  const hasConversation = turns.length > 0;
  const anchorClass = narrow ? 'assistant-panel-sheet' : 'assistant-panel-pop';
  const closingClass = closing ? 'is-closing' : '';

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={
        <div className="flex items-center gap-2.5">
          <span className="assistant-logo-badge ring-1 ring-inset ring-[var(--sf-hairline)]">
            <img src={brandLogo} alt="" aria-hidden />
          </span>
          <div className="flex min-w-0 flex-col">
            <div className="flex items-center gap-1.5">
              <span className="text-body font-semibold leading-5 text-primary">Starveil</span>
              <span className="rounded-control bg-[var(--sf-assistant-card)] px-1.5 py-0.5 font-mono text-micro font-semibold leading-none text-accent ring-1 ring-inset ring-[var(--sf-hairline-soft)]">
                AI
              </span>
            </div>
            <span className="text-micro font-normal leading-4 text-tertiary">
              {busy ? '正在检索片库…' : '片库智能选片'}
            </span>
          </div>
          {hasConversation ? (
            <button
              type="button"
              onClick={resetAssistantSession}
              aria-label="新对话"
              className="ml-auto mr-1 inline-flex items-center gap-1 rounded-pill bg-[var(--sf-assistant-card)] px-2.5 py-1 text-micro font-medium text-secondary ring-1 ring-inset ring-[var(--sf-hairline-soft)] transition-colors hover:bg-[var(--sf-assistant-card-hover)] hover:text-primary hover:ring-[var(--sf-hairline)]"
            >
              <Plus className="size-3.5" aria-hidden />
              <span>新对话</span>
            </button>
          ) : null}
        </div>
      }
      placement={narrow ? 'bottom-sheet' : 'bottom-right'}
      scrimOpacity={0.35}
      panelClassName={`${anchorClass} ${closingClass} assistant-panel-glow bg-[var(--sf-assistant-surface)] ring-1 ring-inset ring-[var(--sf-hairline)] backdrop-blur-2xl shadow-[var(--sf-shadow-soft)]`}
      scrimClassName={`assistant-panel-scrim ${closingClass}`}
      footerClassName="border-t border-[var(--sf-hairline-soft)] bg-transparent pt-3"
      footer={
        <form onSubmit={submit} className="relative flex items-center">
          <input
            value={input}
            onChange={(event) => setInput(event.target.value)}
            placeholder={busy ? 'AI 正在回答中，可点击右侧停止…' : '描述剧情、演员、心情或想找的剧…'}
            aria-label="助手输入"
            className="w-full rounded-pill bg-[var(--sf-assistant-input)] py-3 pl-4 pr-13 text-body text-primary placeholder:text-tertiary ring-1 ring-inset ring-[var(--sf-hairline)] transition-all focus:outline-none focus:ring-accent/55"
            disabled={busy}
          />
          {busy ? (
            <button
              type="button"
              onClick={stopAssistantStream}
              aria-label="停止生成"
              title="停止生成"
              className="absolute right-1.5 grid size-9 place-items-center rounded-full bg-danger/15 text-danger ring-1 ring-inset ring-danger/30 transition-transform hover:scale-105 active:scale-95"
            >
              <Stop className="size-4" weight="fill" aria-hidden />
            </button>
          ) : (
            <button
              type="submit"
              className={`absolute right-1.5 grid size-9 place-items-center rounded-full transition-all ${
                input.trim()
                  ? 'bg-accent text-on-accent shadow-[0_6px_18px_var(--color-accent-soft)] hover:brightness-110 active:scale-95'
                  : 'bg-[var(--sf-assistant-card)] text-tertiary ring-1 ring-inset ring-[var(--sf-hairline-soft)]'
              }`}
              disabled={!input.trim()}
              aria-label="发送"
            >
              <PaperPlaneRight className="size-4" weight="fill" aria-hidden />
            </button>
          )}
        </form>
      }
    >
      {!hasConversation ? (
        <AssistantEmptyState busy={busy} onSelectPreset={(prompt) => void sendAssistantMessage(prompt)} />
      ) : (
        <div className="flex flex-col gap-6 pb-2">
          {turns.map((turn) => (
            <AssistantTurnView
              key={turn.id}
              turn={turn}
              onRetry={(q) => void sendAssistantMessage(q, turn.id)}
            />
          ))}
          <div ref={bottomRef} className="h-px" aria-hidden />
        </div>
      )}
    </Dialog>
  );
}
