import { useState } from 'react';
import type { DanmuConfig } from './DanmuControls';

type Props = {
  config: DanmuConfig;
  onChange: (patch: Partial<DanmuConfig>) => void;
  onReset: () => void;
};

function Toggle({ label, on, onClick }: { label: string; on: boolean; onClick: () => void }) {
  return (
    <button type="button" onClick={onClick} className="flex items-center gap-2 text-body text-onimage">
      <span
        className={`relative h-5 w-9 rounded-pill transition-colors ${on ? 'bg-onimage' : 'bg-onimage/25'}`}
      >
        <span
          className={`absolute top-0.5 size-4 rounded-pill transition-transform ${
            on ? 'left-0.5 translate-x-4 bg-cinema' : 'left-0.5 bg-onimage'
          }`}
        />
      </span>
      {label}
    </button>
  );
}

/** 参考站弹幕配置面板：滑杆、区域双滑杆、屏蔽开关、屏蔽词。 */
export function DanmuPanel({ config, onChange, onReset }: Props) {
  const [word, setWord] = useState('');

  const addWord = () => {
    const value = word.trim();
    if (!value || config.blocked.length >= 20 || config.blocked.includes(value)) return;
    onChange({ blocked: [...config.blocked, value] });
    setWord('');
  };

  return (
    <div className="danmu-panel text-body text-onimage shadow-2xl">
      <div className="space-y-1">
        <label className="flex items-center gap-4">
          <span className="w-14 shrink-0">不透明度</span>
          <input
            type="range"
            min={0}
            max={100}
            value={Math.round(config.opacity * 100)}
            onChange={(event) => onChange({ opacity: Number(event.target.value) / 100 })}
            className="danmu-range min-w-0 flex-1"
            aria-label="不透明度"
          />
          <span className="w-10 shrink-0 text-right text-onimage/70">{Math.round(config.opacity * 100)}%</span>
        </label>

        <label className="flex items-center gap-4">
          <span className="w-14 shrink-0">弹幕速度</span>
          <input
            type="range"
            min={0}
            max={100}
            value={config.speed}
            onChange={(event) => onChange({ speed: Number(event.target.value) })}
            className="danmu-range min-w-0 flex-1"
            aria-label="弹幕速度"
          />
          <span className="w-10 shrink-0 text-right text-onimage/70">{config.speed}%</span>
        </label>

        <div>
          <div className="flex items-center gap-4">
            <span className="w-14 shrink-0">显示区域</span>
            <div className="relative h-5 min-w-0 flex-1">
              <div className="absolute inset-x-0 top-1/2 h-0.5 -translate-y-1/2 bg-onimage/25" />
              <div
                className="absolute top-1/2 h-0.5 -translate-y-1/2 bg-onimage"
                style={{ left: `${config.areaStart}%`, right: `${100 - config.areaEnd}%` }}
              />
              <input
                type="range"
                min={0}
                max={100}
                value={config.areaStart}
                onChange={(event) =>
                  onChange({ areaStart: Math.min(Number(event.target.value), config.areaEnd - 5) })
                }
                className="danmu-range absolute inset-0"
                aria-label="显示区域起点"
              />
              <input
                type="range"
                min={0}
                max={100}
                value={config.areaEnd}
                onChange={(event) =>
                  onChange({ areaEnd: Math.max(Number(event.target.value), config.areaStart + 5) })
                }
                className="danmu-range absolute inset-0"
                aria-label="显示区域终点"
              />
            </div>
            <span className="w-10 shrink-0 text-right text-onimage/70">{config.areaEnd}%</span>
          </div>
          <div className="ml-18 mt-1 flex justify-between pr-14 text-micro text-onimage/45">
            <span>{config.areaStart}%</span>
            <span>50%</span>
            <span>{config.areaEnd}%</span>
          </div>
        </div>
      </div>

      <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-2">
        <Toggle label="顶部屏蔽" on={config.maskTop} onClick={() => onChange({ maskTop: !config.maskTop })} />
        <Toggle
          label="滚动屏蔽"
          on={config.maskScroll}
          onClick={() => onChange({ maskScroll: !config.maskScroll })}
        />
        <Toggle
          label="底部屏蔽"
          on={config.maskBottom}
          onClick={() => onChange({ maskBottom: !config.maskBottom })}
        />
      </div>

      <p className="mt-2 text-body">屏蔽词（{config.blocked.length}/20）</p>
      <div className="mt-2 flex h-8 items-center overflow-hidden rounded-control bg-onimage/10">
        <input
          value={word}
          onChange={(event) => setWord(event.target.value.slice(0, 20))}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault();
              addWord();
            }
          }}
          placeholder="请输入屏蔽关键词"
          aria-label="屏蔽关键词"
          className="min-w-0 flex-1 bg-transparent px-4 text-body text-onimage outline-none placeholder:text-onimage/45"
        />
        <button
          type="button"
          onClick={addWord}
          disabled={!word.trim() || config.blocked.length >= 20}
          className="h-8 w-14 shrink-0 bg-onimage/15 text-body text-onimage disabled:opacity-40"
        >
          添加
        </button>
      </div>
      <textarea
        value={config.blocked.join('\n')}
        readOnly
        rows={3}
        aria-label="已屏蔽关键词"
        className="mt-2 w-full resize-none rounded-control bg-onimage/10 px-4 py-3 text-body leading-6 text-onimage/70 outline-none"
      />

      <button
        type="button"
        onClick={onReset}
        className="mx-auto mt-2 block h-8 rounded-button bg-onimage/10 px-5 text-body text-onimage"
      >
        恢复默认
      </button>
    </div>
  );
}
