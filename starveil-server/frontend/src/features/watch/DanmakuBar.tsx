import { useState } from 'react';
import { PaperPlaneRight } from '@phosphor-icons/react';

type Props = {
  disabled: boolean;
  pendingCount: number;
  sending: boolean;
  notice: string;
  onSend: (text: string, type: number) => void;
};

const TYPES = [
  { value: 0, label: '滚动' },
  { value: 1, label: '顶部' },
  { value: 2, label: '底部' },
] as const;

export function DanmakuBar({ disabled, pendingCount, sending, notice, onSend }: Props) {
  const [text, setText] = useState('');
  const [type, setType] = useState(0);

  const submit = () => {
    const value = text.trim();
    if (!value || disabled) return;
    onSend(value.slice(0, 200), type);
    setText('');
  };

  return (
    <div className="rounded-card border border-ink-700 bg-ink-900/40 p-3">
      <form
        className="flex flex-wrap items-center gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <input
          value={text}
          onChange={(event) => setText(event.target.value)}
          maxLength={200}
          placeholder={disabled ? '登录后发弹幕' : '发一条弹幕…'}
          aria-label="弹幕内容"
          className="min-w-40 flex-1 rounded-control border border-ink-600 bg-page px-3 py-2 text-body text-ink-100 outline-none transition placeholder:text-ink-500 focus:border-aqua"
        />
        <select
          value={type}
          onChange={(event) => setType(Number(event.target.value))}
          aria-label="弹幕位置"
          className="rounded-control border border-ink-600 bg-page px-2 py-2 text-kicker text-ink-100 outline-none focus:border-aqua"
        >
          {TYPES.map((item) => (
            <option key={item.value} value={item.value}>
              {item.label}
            </option>
          ))}
        </select>
        <button
          type="submit"
          disabled={disabled || sending || text.trim().length === 0}
          className="inline-flex items-center gap-1 rounded-pill bg-aqua px-4 py-2 text-kicker font-semibold text-void transition hover:bg-aqua-soft disabled:cursor-not-allowed disabled:opacity-40"
        >
          <PaperPlaneRight className="size-3.5" aria-hidden />
          {sending ? '发送中' : '发送'}
        </button>
      </form>
      <p className="mt-2 text-micro text-ink-500">
        {notice || (disabled ? '未登录也能看弹幕，登录后才能发送。' : '弹幕需审核，通过后其他人可见。')}
        {pendingCount > 0 ? ` 你还有 ${pendingCount} 条待审。` : ''}
      </p>
    </div>
  );
}
