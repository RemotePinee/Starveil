/**
 * AI 找片助手页（C 端）。
 *
 * 交互：输入关键词 → 发一条消息 → 显示回答 + 结果卡片。
 * 后端未接通前 askAssistant 返回占位结果，页面骨架与交互已就绪。
 *
 * 复用：Chip / Button / States（EmptyState/ErrorState）与全局 token；
 * 不新建 Tooltip/Dropdown（架构确认本次不做，另开 shared/ui PR）。
 */
import { useState, type FormEvent } from 'react';
import { PaperPlaneRight, Sparkle } from '@phosphor-icons/react';
import { askAssistant, type AssistantResult } from '@/shared/api/assistant';
import { EmptyState, ErrorState } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';
import { AssistantResultCard } from './AssistantResultCard';

export function AssistantPage() {
  const [input, setInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<AssistantResult | null>(null);
  const [error, setError] = useState('');

  async function submit(event: FormEvent) {
    event.preventDefault();
    const message = input.trim();
    if (!message || busy) return;
    setBusy(true);
    setError('');
    try {
      setResult(await askAssistant(message));
    } catch {
      setError('助手暂时不可用，请稍后重试');
    } finally {
      setBusy(false);
    }
  }

  return (
    <main className="screen-pad">
      <div className="page-shell-narrow">
        <header className="flex items-center gap-2">
          <Sparkle className="size-6 text-accent" aria-hidden />
          <h1 className="display-title text-title text-primary">AI 找片</h1>
        </header>
        <p className="mt-2 text-body text-secondary">
          描述你想看的内容，我来帮你找。
        </p>

        <form onSubmit={submit} className="mt-6 flex gap-2">
          <input
            value={input}
            onChange={(event) => setInput(event.target.value)}
            placeholder="例如：2023 年的科幻片，评分高的"
            aria-label="助手输入"
            className="min-w-0 flex-1 rounded-pill bg-raised px-5 py-3 text-body text-primary placeholder:text-tertiary"
            disabled={busy}
          />
          <button
            type="submit"
            className={buttonClass('primary', 'md', 'shrink-0')}
            disabled={busy || !input.trim()}
            aria-label="发送"
          >
            <PaperPlaneRight className="size-5" aria-hidden />
          </button>
        </form>

        <div className="mt-6">
          {error ? <ErrorState message={error} /> : null}
          {!error && result?.degraded?.notice ? (
            <p className="rounded-lg bg-raised px-4 py-3 text-micro text-tertiary">
              {result.degraded.notice}
            </p>
          ) : null}
          {!error && result ? (
            <>
              {result.text ? (
                <p className="mb-4 whitespace-pre-wrap text-body leading-7 text-primary">
                  {result.text}
                </p>
              ) : null}
              {result.cards.length > 0 ? (
                <div className="flex flex-col gap-3">
                  {result.cards.map((card, i) => (
                    <AssistantResultCard key={card.vod_id} card={card} index={i + 1} />
                  ))}
                </div>
              ) : result.text ? null : (
                <EmptyState title="没有找到相关影片" hint="换个关键词试试" />
              )}
            </>
          ) : null}
        </div>
      </div>
    </main>
  );
}
