/**
 * AI 找片面板：桌面右下浮层 / 移动端底部抽屉。
 *
 * 用全局 `Dialog` 的 `placement` 扩展（不新建第二套弹层），
 * 因此 Esc / 焦点捕获 / 滚动锁定 / 关闭还原焦点都由 Dialog 负责。
 *
 * 内容复用现有 SSE 逻辑（`askAssistant`）与卡片 variant（`AssistantResultCard`），
 * 不重写数据层。
 */
import { useEffect, useRef, useState, type FormEvent } from 'react';
import { PaperPlaneRight } from '@phosphor-icons/react';
import { Dialog } from '@/shared/ui/Dialog';
import { Chip } from '@/shared/ui/Chip';
import { askAssistant, type AssistantCard, type AssistantDegradedReason } from '@/shared/api/assistant';
import { buttonClass } from '@/shared/ui/Button';
import { AssistantResultCard } from './AssistantResultCard';

/** 预选提示词：一键发送，不额外确认。 */
const PRESETS = ['恐怖片', '2024 高分悬疑', '类似《繁花》的剧', '下饭喜剧'];

/** 降级/加载/空态文案：逐字取自 Ui设计 稿，不要改写。 */
const DEGRADED_TEXT: Record<AssistantDegradedReason, string> = {
  quota_exceeded: '今日 AI 找片次数已用完，已改为关键词搜索。',
  redis_unavailable: '智能会话暂时不可用，本次按关键词查找。',
  model_unavailable: '智能解析暂时不可用，已按关键词为你查找。',
  guest_keyword: '游客可使用关键词找片；登录后可按剧情、演员和相似作品描述。',
  too_many_streams: '当前同时使用的人较多，已改为关键词搜索。',
};

const LOADING_TEXT = '正在理解你的描述，并从片库查找…';
const EMPTY_TEXT = '没有找到完全匹配的影片。可以减少年份或地区限制，再试一次。';
const ERROR_TEXT = '这次查找没有完成。';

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

export function AssistantPanel({ open, onClose }: { open: boolean; onClose: () => void }) {
  const narrow = useIsNarrow();
  const [input, setInput] = useState('');
  const [busy, setBusy] = useState(false);
  const [text, setText] = useState('');
  const [cards, setCards] = useState<AssistantCard[]>([]);
  const [degraded, setDegraded] = useState<AssistantDegradedReason | ''>('');
  const [error, setError] = useState('');
  const [asked, setAsked] = useState(false);
  // 上次提问：错误态「重试」按钮要重发同一条
  const [lastQuery, setLastQuery] = useState('');
  const abortRef = useRef<AbortController | null>(null);

  useEffect(() => () => abortRef.current?.abort(), []);

  async function send(message: string) {
    if (!message.trim() || busy) return;
    setLastQuery(message);
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;

    setBusy(true);
    setError('');
    setText('');
    setCards([]);
    setDegraded('');
    setAsked(true);

    try {
      await askAssistant(message.trim(), {
        signal: controller.signal,
        onEvent: (event) => {
          if (event.type === 'meta' && event.degraded) setDegraded(event.degraded_reason);
          if (event.type === 'delta') setText((prev) => prev + event.text);
          if (event.type === 'cards') setCards(event.cards);
        },
      });
    } catch (err) {
      if (err instanceof DOMException && err.name === 'AbortError') return;
      setError('failed');
    } finally {
      setBusy(false);
    }
  }

  function submit(event: FormEvent) {
    event.preventDefault();
    const message = input;
    setInput('');
    void send(message);
  }

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="AI 找片"
      placement={narrow ? 'bottom-sheet' : 'bottom-right'}
      scrimOpacity={0.35}
      panelClassName={narrow ? 'assistant-panel-sheet' : 'assistant-panel-pop'}
      scrimClassName="assistant-panel-scrim"
      footer={
        <form onSubmit={submit} className="flex gap-2">
          <input
            value={input}
            onChange={(event) => setInput(event.target.value)}
            placeholder="描述你想看的内容…"
            aria-label="助手输入"
            className="min-w-0 flex-1 rounded-pill bg-raised px-4 py-2.5 text-body text-primary placeholder:text-tertiary"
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
      }
    >
      {!asked ? (
        <div className="flex flex-col gap-3">
          <p className="text-micro text-tertiary">试试这些：</p>
          <div className="flex flex-wrap gap-2">
            {PRESETS.map((preset, index) => (
              <span key={preset} style={{ '--i': index } as React.CSSProperties} className="assistant-preset">
                <Chip onClick={() => void send(preset)} disabled={busy}>
                  {preset}
                </Chip>
              </span>
            ))}
          </div>
        </div>
      ) : (
        <div className="flex flex-col gap-3">
          {degraded ? (
            <p className="rounded-lg bg-raised px-3 py-2 text-micro text-tertiary">
              {DEGRADED_TEXT[degraded]}
            </p>
          ) : null}
          {error ? (
            <div className="flex flex-col gap-2">
              <p className="text-micro text-danger">{ERROR_TEXT}</p>
              <button
                type="button"
                className={buttonClass('secondary', 'sm', 'self-start')}
                onClick={() => void send(lastQuery)}
              >
                重试
              </button>
            </div>
          ) : null}
          {text ? (
            <p className="whitespace-pre-wrap text-body leading-6 text-primary">{text}</p>
          ) : null}
          {busy && !text ? <p className="text-micro text-tertiary">{LOADING_TEXT}</p> : null}
          {cards.length > 0 ? (
            <div className="flex flex-col gap-2">
              {cards.map((card, index) => (
                <AssistantResultCard key={card.vod_id} card={card} index={index + 1} />
              ))}
            </div>
          ) : null}
          {!busy && !text && cards.length === 0 && !degraded && !error ? (
            <p className="text-micro text-tertiary">{EMPTY_TEXT}</p>
          ) : null}
        </div>
      )}
    </Dialog>
  );
}
