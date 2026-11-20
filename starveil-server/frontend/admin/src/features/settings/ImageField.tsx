/**
 * ImageField：图片字段编辑器。
 *
 * 布局只有一段：[输入框 ……… 缩略图][选图]
 * 「上传新图」和「从图库里挑」都收进 MediaPicker，字段本身只留一个入口，
 * 不再并排塞两个按钮（那样既挤又让人分不清该点哪个）。
 * 输入框仍然可以直接粘外链。
 */
import { useState } from 'react';
import { MediaPicker } from '@/components/ui/MediaPicker';

export function ImageField({
  value,
  onChange,
  ariaLabel,
}: {
  value: string;
  onChange: (v: string) => void;
  ariaLabel?: string;
}) {
  const [picking, setPicking] = useState(false);

  return (
    <div className="flex min-w-0 flex-1 items-center gap-2">
      <div className="flex h-(--sf-control-height) min-w-0 flex-1 items-center gap-2 rounded-control bg-tile2 px-2">
        <input
          value={value}
          aria-label={ariaLabel}
          onChange={(e) => onChange(e.target.value)}
          placeholder="图片地址，或点右侧选图"
          className="min-w-0 flex-1 bg-transparent text-sm text-fg outline-none"
        />
        {value ? (
          <img
            src={value}
            alt=""
            className="h-6 w-6 shrink-0 rounded-tiny bg-tile object-cover"
            onError={(e) => {
              e.currentTarget.style.visibility = 'hidden';
            }}
          />
        ) : null}
      </div>
      <button
        type="button"
        onClick={() => setPicking(true)}
        className="btn btn-ghost h-(--sf-control-height) shrink-0 px-3 text-mini"
        aria-label="选择图片"
      >
        选图
      </button>
      <MediaPicker open={picking} onClose={() => setPicking(false)} onPick={onChange} />
    </div>
  );
}
