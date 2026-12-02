import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { DanmuControls, type DanmuConfig } from './DanmuControls';
import { DanmuColorPicker, resolveDanmuColor } from './DanmuColorPicker';

type Props = {
  controls: {
    enabled: boolean;
    config: DanmuConfig;
    onToggle: () => void;
    onChange: (patch: Partial<DanmuConfig>) => void;
    onReset: () => void;
  };
  value: string;
  onChange: (value: string) => void;
  onSubmit: (mode: 0 | 1 | 2, color: string) => void;
  loggedIn: boolean;
  redirect: string;
};

/** 输入框左侧是弹幕设置/开关，右侧是颜色配置 + 发送/登录。 */
export function DanmuComposer({ controls, value, onChange, onSubmit, loggedIn, redirect }: Props) {
  const [mode, setMode] = useState<0 | 1 | 2>(0);
  const [color, setColor] = useState('--color-onimage');

  return (
    <div className="ml-auto flex min-w-0 items-center gap-2">
      <DanmuControls {...controls} />
      <form
        className="watch-send relative flex min-w-0 items-center gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          onSubmit(mode, resolveDanmuColor(color));
        }}
      >
        <input
          value={value}
          onChange={(event) => onChange(event.target.value)}
          maxLength={200}
          placeholder="来发表弹幕吧～"
          aria-label="弹幕内容"
          className="watch-send-input ml-2.5"
        />
        <DanmuColorPicker mode={mode} color={color} onMode={setMode} onColor={setColor} />
        {loggedIn ? (
          <button
            type="submit"
            className="mr-1 h-6 w-16 shrink-0 rounded-control bg-raised text-body font-medium text-primary"
          >
            发送
          </button>
        ) : (
          <Link
            to="/login"
            search={{ redirect }}
            className="mr-1 flex h-6 w-16 shrink-0 items-center justify-center rounded-control bg-raised text-body font-medium text-primary"
          >
            登录
          </Link>
        )}
      </form>
    </div>
  );
}
