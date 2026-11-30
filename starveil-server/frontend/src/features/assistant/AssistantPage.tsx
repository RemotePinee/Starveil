/**
 * AI 找片助手页（C 端）。
 *
 * 交互：输入关键词 → POST v1.assistant/chat → 消费 SSE：
 *   meta（tier/degraded）→ delta（逐段追加回答）→ cards（结果卡）→ done
 *
 * 降级（超配额/Redis 不可用/模型不可用）HTTP 仍 200，页面显示提示 + 关键词结果，不弹错误。
 *
 * 复用：全局 Button/EmptyState/ErrorState 与 token；弹层用 shared/ui（Tooltip/Dropdown/Dialog）。
 */
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { PaperPlaneRight, Sparkle } from '@phosphor-icons/react';
import { askAssistant, type AssistantCard, type AssistantDegradedReason } from '@/shared/api/assistant';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';
import { Tooltip } from '@/shared/ui/Tooltip';
import { AssistantResultCard } from './AssistantResultCard';

/** 降级原因 → 给用户看的一句话。 */
const DEGRADED_TEXT: Record<AssistantDegradedReason, string> = {
  quota_exceeded: '今日 AI 次数已用完，已改为关键词搜索',
  redis_unavailable: 'AI 服务暂时不可用，已改为关键词搜索',
  model_unavailable: 'AI 服务暂时不可用，已改为关键词搜索',
  guest_keyword: '登录后可使用完整 AI 找片，当前为关键词搜索',
  too_many_streams: '同时问的人太多，本次已改为关键词搜索',
};

export function AssistantPage() {
  const [input, setInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [text, setText] = useState('');
  const [cards, setCards] = useState<AssistantCard[]>([]);
  const [degraded, setDegraded] = useState<AssistantDegradedReason | ''>('');
  const [error, setError] = useState('');
  const abortRef = useRef<AbortController | null>(null);

  // 卸载时取消在途流：后端跟着取消上游 LLM，不白烧 token
  useEffect(() => () => abortRef.current?.abort(), []);

  async function submit(event: FormEvent) {
    event.preventDefault();
    const message = input.trim();
    if (!message || busy) return;

    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    setBusy(true);
    setError('');
    setText('');
    setCards([]);
    setDegraded('');

    try {
      await askAssistant(message, {
        signal: controller.signal,
        onEvent: (event) => {
          if (event.type === 'meta' && event.degraded) setDegraded(event.degraded_reason);
          if (event.type === 'delta') setText((prev) => prev + event.text);
          if (event.type === 'cards') setCards(event.cards);
        },
      });
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return;
      setError('助手暂时不可用，请稍后重试');
    } finally {
      setBusy(false);
    }
  }

  const asked = Boolean(text || cards.length || degraded || error);

  return (
    <main className="screen-pad">
      <div className="page-shell-narrow">
        <header className="flex items-center gap-2">
          <Sparkle className="size-6 text-accent" aria-hidden />
          <h1 className="display-title text-title text-primary">AI 找片</h1>
        </header>
        <p className="mt-2 text-body text-secondary">描述你想看的内容，我来帮你找。</p>

        <form onSubmit={submit} className="mt-6 flex gap-2">
          <input
            value={input}
            onChange={(event) => setInput(event.target.value)}
            placeholder="例如：2023 年的科幻片，评分高的"
            aria-label="助手输入"
            className="min-w-0 flex-1 rounded-pill bg-raised px-5 py-3 text-body text-primary placeholder:text-tertiary"
            disabled={busy}
          />
          <Tooltip content="发送">
            <button
              type="submit"
              className={buttonClass('primary', 'md', 'shrink-0')}
              disabled={busy || !input.trim()}
              aria-label="发送"
            >
              <PaperPlaneRight className="size-5" aria-hidden />
            </button>
          </Tooltip>
        </form>

        <div className="mt-6">
          {degraded ? (
            <p className="mb-4 rounded-lg bg-raised px-4 py-3 text-micro text-tertiary">
              {DEGRADED_TEXT[degraded]}
            </p>
          ) : null}

          {error ? <ErrorState message={error} /> : null}

          {!error && text ? (
            <p className="mb-4 whitespace-pre-wrap text-body leading-7 text-primary">{text}</p>
          ) : null}

          {!error && cards.length > 0 ? (
            <div className="flex flex-col gap-3">
              {cards.map((card, index) => (
                <AssistantResultCard key={card.vod_id} card={card} index={index + 1} />
              ))}
            </div>
          ) : null}

          {!error && asked && !text && cards.length === 0 && !degraded ? (
            <EmptyState title="没有找到相关影片" hint="换个关键词试试" />
          ) : null}

          {busy && !text ? (
            <div className="flex items-center gap-3 text-micro text-tertiary">
              <span className="size-4 animate-spin rounded-full border-2 border-primary/20 border-t-accent" />
              正在找片…
            </div>
          ) : null}
        </div>
      </div>
    </main>
  );
}
