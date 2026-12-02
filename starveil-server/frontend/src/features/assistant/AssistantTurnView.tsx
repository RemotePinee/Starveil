/**
 * 助手对话面板的空态、思考骨架与单轮对话气泡。
 *
 * 使用品牌标识 `starveil-mark-transparent.png` 替代通用星星图标，
 * 整体采用无边框明度阶梯排版，贴合全站流媒体视觉语言。
 */
import { useState } from 'react';
import {
  ArrowClockwise,
  ArrowUpRight,
  Check,
  Copy,
  MagnifyingGlass,
  WarningCircle,
} from '@phosphor-icons/react';
import brandLogo from '@/assets/starveil-mark-transparent.png';
import type { AssistantCard, AssistantDegradedReason } from '@/shared/api/assistant';
import { buttonClass } from '@/shared/ui/Button';
import { AssistantCardsRail } from './AssistantResultCard';
import { AssistantRichText } from './AssistantRichText';

export type AssistantTurn = {
  id: string;
  question: string;
  statusText?: string;
  answer: string;
  cards: AssistantCard[];
  degraded: AssistantDegradedReason | '';
  error: string;
  streaming: boolean;
};

type PresetItem = {
  tag: string;
  prompt: string;
  hint: string;
};

const PRESETS: PresetItem[] = [
  { tag: '高分悬疑', prompt: '悬疑', hint: '推理反转 · 口碑佳作' },
  { tag: '热播国漫', prompt: '修仙', hint: '高燃奇幻 · 热门连载' },
  { tag: '下饭喜剧', prompt: '喜剧', hint: '轻松解压 · 适合周末' },
  { tag: '惊悚精选', prompt: '恐怖', hint: '高能刺激 · 深夜片单' },
];

const CAPABILITIES = ['剧情线索', '演员导演', '情绪片单', '相似推荐'];

const DEGRADED_TEXT: Record<AssistantDegradedReason, string> = {
  quota_exceeded: '今日 AI 找片次数已用完，已改为关键词搜索。',
  redis_unavailable: '智能会话暂时不可用，本次按关键词查找。',
  model_unavailable: '智能解析暂时不可用，已按关键词为你查找。',
  guest_keyword: '游客模式使用关键词找片；登录后支持连续追问与剧情语义理解。',
  too_many_streams: '当前同时使用的人较多，已改为关键词搜索。',
};

const EMPTY_RESULT_TEXT = '片库里暂未匹配到完全符合的影片，可以放宽年份、地区或换个剧情关键词试试。';
const ERROR_TEXT = '这次查找没有完成，请重试或换个问法。';

export function AssistantEmptyState({
  busy,
  onSelectPreset,
}: {
  busy: boolean;
  onSelectPreset: (prompt: string) => void;
}) {
  return (
    <div className="flex min-h-full flex-col justify-between gap-6 py-2">
      <div className="flex flex-col items-center pt-4 text-center">
        <span className="assistant-logo-hero">
          <img src={brandLogo} alt="" aria-hidden />
        </span>
        <h3 className="mt-4 text-title font-semibold tracking-tight text-primary">
          告诉我你想看什么
        </h3>
        <p className="mt-1.5 max-w-xs text-kicker leading-5 text-secondary">
          记住一段模糊剧情、某个导演演员，或一种当下心情，我都能从片库里帮你精准筛选。
        </p>
        <div className="mt-4 flex flex-wrap justify-center gap-1.5">
          {CAPABILITIES.map((cap) => (
            <span
              key={cap}
              className="rounded-pill bg-[var(--sf-assistant-card)] px-2.5 py-1 text-micro text-secondary ring-1 ring-inset ring-[var(--sf-hairline-soft)]"
            >
              {cap}
            </span>
          ))}
        </div>
      </div>

      <div className="flex flex-col gap-2">
        <p className="px-1 text-micro font-medium uppercase tracking-wider text-tertiary">
          试试这样问
        </p>
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
          {PRESETS.map((item, index) => (
            <button
              key={item.prompt}
              type="button"
              disabled={busy}
              onClick={() => onSelectPreset(item.prompt)}
              style={{ '--i': index } as React.CSSProperties}
              className="assistant-preset group flex flex-col justify-between gap-2 rounded-panel bg-[var(--sf-assistant-card)] p-3 text-left ring-1 ring-inset ring-[var(--sf-hairline-soft)] transition-all duration-200 hover:-translate-y-0.5 hover:bg-[var(--sf-assistant-card-hover)] hover:ring-[var(--sf-hairline)] disabled:opacity-40"
            >
              <div className="flex items-center justify-between gap-2">
                <span className="text-micro font-medium text-accent">{item.tag}</span>
                <ArrowUpRight
                  className="size-3.5 text-tertiary transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5 group-hover:text-primary"
                  aria-hidden
                />
              </div>
              <p className="text-kicker font-medium leading-5 text-primary">{item.prompt}</p>
              <p className="text-micro text-tertiary">{item.hint}</p>
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}

function ThinkingSkeleton({ statusText }: { statusText?: string }) {
  return (
    <div className="assistant-msg-in flex flex-col gap-2.5">
      <div className="flex items-center gap-2.5 py-1">
        <div className="flex items-center gap-1" aria-hidden>
          <span className="assistant-dot" style={{ '--d': 0 } as React.CSSProperties} />
          <span className="assistant-dot" style={{ '--d': 1 } as React.CSSProperties} />
          <span className="assistant-dot" style={{ '--d': 2 } as React.CSSProperties} />
        </div>
        <span className="text-kicker text-secondary">{statusText || '正在理解你的描述并检索片库…'}</span>
      </div>
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2" aria-hidden>
        {[0, 1, 2, 3].map((idx) => (
          <div
            key={idx}
            className="flex items-center gap-2.5 rounded-panel bg-[var(--sf-assistant-card)] p-2 ring-1 ring-inset ring-[var(--sf-hairline-soft)]"
          >
            <div className="assistant-shimmer assistant-grid-poster shrink-0 rounded-control" />
            <div className="flex flex-1 flex-col gap-1.5">
              <div className="assistant-shimmer h-3.5 w-4/5 rounded-control" />
              <div className="assistant-shimmer h-3 w-3/5 rounded-control" />
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}

export function AssistantTurnView({
  turn,
  onRetry,
}: {
  turn: AssistantTurn;
  onRetry: (question: string) => void;
}) {
  const [copied, setCopied] = useState(false);

  async function copyAnswer() {
    if (!turn.answer || typeof navigator === 'undefined' || !navigator.clipboard) return;
    try {
      await navigator.clipboard.writeText(turn.answer);
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    } catch {
      // 剪贴板权限受限时静默忽略
    }
  }

  const showEmptyNotice =
    !turn.streaming && !turn.answer && turn.cards.length === 0 && !turn.degraded && !turn.error;

  return (
    <div className="assistant-msg-in flex flex-col gap-3">
      {/* 用户气泡 */}
      <div className="flex justify-end">
        <p className="max-w-[84%] rounded-2xl rounded-br-sm bg-[var(--sf-assistant-bubble)] px-4 py-2 text-body leading-6 text-primary ring-1 ring-inset ring-[var(--sf-hairline)] shadow-[var(--sf-card-score-shadow)]">
          {turn.question}
        </p>
      </div>

      {/* Agent 回复流 */}
      <div className="flex flex-col gap-2.5">
        <div className="flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <span className="size-2 rounded-full bg-accent" aria-hidden />
            <span className="text-micro font-medium text-secondary">Starveil AI</span>
            {turn.streaming ? (
              <span className="text-micro text-accent">
                {turn.answer ? '· 生成中' : '· 检索中'}
              </span>
            ) : turn.cards.length > 0 ? (
              <span className="text-micro text-tertiary">· 精选 {turn.cards.length} 部</span>
            ) : null}
          </div>

          {!turn.streaming && turn.answer ? (
            <button
              type="button"
              onClick={() => void copyAnswer()}
              aria-label="复制回答"
              className="inline-flex items-center gap-1 rounded-control px-2 py-0.5 text-micro text-tertiary transition-colors hover:bg-raised hover:text-primary"
            >
              {copied ? (
                <>
                  <Check className="size-3.5 text-success" aria-hidden />
                  <span className="text-success">已复制</span>
                </>
              ) : (
                <>
                  <Copy className="size-3.5" aria-hidden />
                  <span>复制</span>
                </>
              )}
            </button>
          ) : null}
        </div>

        {turn.degraded ? (
          <div className="flex items-start gap-2 rounded-panel bg-[var(--sf-assistant-card)] px-3 py-2 text-micro leading-5 text-secondary ring-1 ring-inset ring-[var(--sf-hairline-soft)]">
            <MagnifyingGlass className="mt-0.5 size-3.5 shrink-0 text-accent" aria-hidden />
            <span>{DEGRADED_TEXT[turn.degraded]}</span>
          </div>
        ) : null}

        {turn.error ? (
          <div className="flex flex-col gap-2.5 rounded-panel bg-danger/10 p-3.5">
            <div className="flex items-center gap-2 text-kicker text-danger">
              <WarningCircle className="size-4 shrink-0" aria-hidden />
              <span>{ERROR_TEXT}</span>
            </div>
            <button
              type="button"
              className={buttonClass('secondary', 'sm', 'self-start')}
              onClick={() => onRetry(turn.question)}
            >
              <ArrowClockwise className="size-3.5" aria-hidden />
              重新生成
            </button>
          </div>
        ) : null}

        {turn.streaming && !turn.answer ? <ThinkingSkeleton statusText={turn.statusText} /> : null}

        {turn.answer ? (
          <div className="pl-0.5">
            <AssistantRichText text={turn.answer} streaming={turn.streaming} />
          </div>
        ) : null}

        {turn.cards.length > 0 ? <AssistantCardsRail cards={turn.cards} /> : null}

        {showEmptyNotice ? (
          <p className="rounded-panel bg-[var(--sf-assistant-card)] px-3.5 py-3 text-kicker leading-5 text-secondary ring-1 ring-inset ring-[var(--sf-hairline-soft)]">
            {EMPTY_RESULT_TEXT}
          </p>
        ) : null}
      </div>
    </div>
  );
}
