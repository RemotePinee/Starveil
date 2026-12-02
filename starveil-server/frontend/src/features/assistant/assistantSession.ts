/**
 * C 端 AI 助手内存会话存储（模块级单例，useSyncExternalStore 订阅）。
 *
 * 生命周期约定：
 * - 关闭对话框或跳转详情/播放页时保留当前对话记录，下次点击悬浮球继续查看；
 * - 仅在点击「新对话」或手动刷新浏览器时清空，不落 localStorage。
 */
import { useSyncExternalStore } from 'react';
import { askAssistant, type AssistantDegradedReason } from '@/shared/api/assistant';
import type { AssistantTurn } from './AssistantTurnView';

type AssistantSessionState = {
  turns: AssistantTurn[];
  busy: boolean;
};

let state: AssistantSessionState = { turns: [], busy: false };
let activeAbort: AbortController | null = null;
const listeners = new Set<() => void>();

function emitChange() {
  for (const fn of listeners) fn();
}

function setState(updater: (prev: AssistantSessionState) => AssistantSessionState) {
  state = updater(state);
  emitChange();
}

function updateTurn(id: string, updater: (prev: AssistantTurn) => AssistantTurn) {
  setState((prev) => ({
    ...prev,
    turns: prev.turns.map((t) => (t.id === id ? updater(t) : t)),
  }));
}

export function useAssistantSession(): AssistantSessionState {
  return useSyncExternalStore(
    (fn) => {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
    () => state,
    () => state,
  );
}

export async function sendAssistantMessage(rawMessage: string, retryTurnId?: string): Promise<void> {
  const message = rawMessage.trim();
  if (!message || state.busy) return;

  activeAbort?.abort();
  const controller = new AbortController();
  activeAbort = controller;

  const turnId = retryTurnId ?? `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`;
  if (retryTurnId) {
    setState((prev) => ({
      busy: true,
      turns: prev.turns.map((t) =>
        t.id === turnId
          ? { ...t, statusText: '', answer: '', cards: [], degraded: '', error: '', streaming: true }
          : t,
      ),
    }));
  } else {
    setState((prev) => ({
      busy: true,
      turns: [
        ...prev.turns,
        {
          id: turnId,
          question: message,
          answer: '',
          cards: [],
          degraded: '',
          error: '',
          streaming: true,
        },
      ],
    }));
  }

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
    setState((prev) => ({ ...prev, busy: false }));
  }
}

export function stopAssistantStream(): void {
  activeAbort?.abort();
  setState((prev) => ({ ...prev, busy: false }));
}

export function resetAssistantSession(): void {
  activeAbort?.abort();
  activeAbort = null;
  state = { turns: [], busy: false };
  emitChange();
}
