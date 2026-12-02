/**
 * AI 找片助手页（C 端）。
 *
 * 与悬浮面板共享 `AssistantEmptyState` / `AssistantTurnView` 与 `AssistantResultCard`，
 * 保留直达页面的完整商业级对话体验。
 */
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { PaperPlaneRight, Plus, Stop } from '@phosphor-icons/react';
import brandLogo from '@/assets/starveil-mark-transparent.png';
import { askAssistant, type AssistantDegradedReason } from '@/shared/api/assistant';
import { buttonClass } from '@/shared/ui/Button';
import { Tooltip } from '@/shared/ui/Tooltip';
import { AssistantEmptyState, AssistantTurnView, type AssistantTurn } from './AssistantTurnView';

export function AssistantPage() {
  const [input, setInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [turns, setTurns] = useState<AssistantTurn[]>([]);
  const abortRef = useRef<AbortController | null>(null);

  useEffect(() => () => abortRef.current?.abort(), []);

  function updateTurn(id: string, updater: (prev: AssistantTurn) => AssistantTurn) {
    setTurns((prev) => prev.map((t) => (t.id === id ? updater(t) : t)));
  }

  async function send(rawMessage: string, retryTurnId?: string) {
    const message = rawMessage.trim();
    if (!message || busy) return;

    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    const turnId = retryTurnId ?? `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
    if (retryTurnId) {
      updateTurn(turnId, (prev) => ({
        ...prev,
        answer: '',
        cards: [],
        degraded: '',
        error: '',
        streaming: true,
      }));
    } else {
      setTurns((prev) => [
        ...prev,
        { id: turnId, question: message, answer: '', cards: [], degraded: '', error: '', streaming: true },
      ]);
    }

    setBusy(true);
    try {
      await askAssistant(message, {
        signal: controller.signal,
        onEvent: (event) => {
          if (event.type === 'meta' && event.degraded) {
            updateTurn(turnId, (prev) => ({
              ...prev,
              degraded: event.degraded_reason as AssistantDegradedReason,
            }));
          } else if (event.type === 'status') {
            updateTurn(turnId, (prev) => ({ ...prev, statusText: event.text }));
          } else if (event.type === 'delta') {
            updateTurn(turnId, (prev) => ({ ...prev, answer: prev.answer + event.text }));
          } else if (event.type === 'cards') {
            updateTurn(turnId, (prev) => ({ ...prev, cards: event.cards }));
          }
        },
      });
    } catch (err) {
      if (!(err instanceof DOMException && err.name === 'AbortError')) {
        updateTurn(turnId, (prev) => ({ ...prev, error: 'failed' }));
      }
    } finally {
      updateTurn(turnId, (prev) => ({ ...prev, streaming: false }));
      setBusy(false);
    }
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    if (busy) {
      abortRef.current?.abort();
      setBusy(false);
      return;
    }
    const message = input;
    setInput('');
    void send(message);
  }

  return (
    <main className="screen-pad">
      <div className="page-shell-narrow">
        <header className="flex items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <span className="assistant-logo-badge">
              <img src={brandLogo} alt="" aria-hidden />
            </span>
            <div>
              <div className="flex items-center gap-2">
                <h1 className="display-title text-title text-primary">Starveil</h1>
                <span className="rounded-control bg-raised px-1.5 py-0.5 font-mono text-micro font-semibold leading-none text-accent">
                  AI
                </span>
              </div>
              <p className="text-micro text-tertiary">片库智能选片</p>
            </div>
          </div>
          {turns.length > 0 ? (
            <button
              type="button"
              onClick={() => {
                abortRef.current?.abort();
                setBusy(false);
                setTurns([]);
              }}
              className={buttonClass('secondary', 'sm')}
            >
              <Plus className="size-4" aria-hidden />
              新对话
            </button>
          ) : null}
        </header>

        <form onSubmit={submit} className="mt-6 flex gap-2">
          <input
            value={input}
            onChange={(event) => setInput(event.target.value)}
            placeholder="例如：2024 年的悬疑剧，评分高的"
            aria-label="助手输入"
            className="min-w-0 flex-1 rounded-pill bg-raised px-5 py-3 text-body text-primary placeholder:text-tertiary ring-1 ring-inset ring-[var(--sf-hairline-soft)] focus:outline-none focus:ring-accent/45"
            disabled={busy}
          />
          <Tooltip content={busy ? '停止生成' : '发送'}>
            <button
              type="submit"
              className={buttonClass(busy ? 'secondary' : 'primary', 'md', 'shrink-0')}
              disabled={!busy && !input.trim()}
              aria-label={busy ? '停止生成' : '发送'}
            >
              {busy ? <Stop className="size-5 text-danger" weight="fill" aria-hidden /> : <PaperPlaneRight className="size-5" weight="fill" aria-hidden />}
            </button>
          </Tooltip>
        </form>

        <div className="mt-6">
          {turns.length === 0 ? (
            <AssistantEmptyState busy={busy} onSelectPreset={(prompt) => void send(prompt)} />
          ) : (
            <div className="flex flex-col gap-6">
              {turns.map((turn) => (
                <AssistantTurnView
                  key={turn.id}
                  turn={turn}
                  onRetry={(q) => void send(q, turn.id)}
                />
              ))}
            </div>
          )}
        </div>
      </div>
    </main>
  );
}
