import { useMemo } from 'react';
import { cn } from '@/shared/lib/cn';

const DIGITS = ['0', '1', '2', '3', '4', '5', '6', '7', '8', '9'] as const;

export type NumericToken =
  | { kind: 'digit'; digit: number; key: string }
  | { kind: 'char'; char: string; key: string };

/**
 * 将格式化后的数字拆成从右往左对齐位序的 token（个位、十位、分隔符…），
 * 这样 9 -> 10 时个位和十位各自稳定衔接，不会整体错位重建。
 */
export function splitNumericTokens(formatted: string): NumericToken[] {
  const chars = Array.from(formatted);
  const tokens: NumericToken[] = [];
  let digitPos = 0;

  for (let i = chars.length - 1; i >= 0; i -= 1) {
    const ch = chars[i] ?? '';
    if (ch >= '0' && ch <= '9') {
      tokens.unshift({ kind: 'digit', digit: Number(ch), key: `d-${digitPos}` });
      digitPos += 1;
    } else {
      tokens.unshift({ kind: 'char', char: ch, key: `c-${i}-${ch}` });
    }
  }
  return tokens;
}

type Props = {
  value: number;
  /** 可选格式化函数，例如 `n => n.toLocaleString('zh-CN')`。 */
  format?: (value: number) => string;
  className?: string;
};

/**
 * 逐位数字滚轮（借鉴 GlyphixTextFx）。
 *
 * 外层保留纯文本的 aria-label + sr-only 兜底读屏，视觉层仅对发生变化的数字位做纵向滚动。
 */
export function AnimatedNumber({ value, format, className }: Props) {
  const text = useMemo(() => (format ? format(value) : String(value)), [value, format]);
  const tokens = useMemo(() => splitNumericTokens(text), [text]);

  return (
    <span className={cn('sf-anim-num tabular-nums', className)} aria-label={text}>
      <span className="sr-only">{text}</span>
      <span aria-hidden className="sf-anim-num__row">
        {tokens.map((token) =>
          token.kind === 'digit' ? (
            <span key={token.key} className="sf-anim-num__slot">
              <span className="sf-anim-num__reel" data-digit={token.digit}>
                {DIGITS.map((d) => (
                  <span key={d} className="sf-anim-num__cell">
                    {d}
                  </span>
                ))}
              </span>
            </span>
          ) : (
            <span key={token.key} className="sf-anim-num__sep">
              {token.char}
            </span>
          ),
        )}
      </span>
    </span>
  );
}
