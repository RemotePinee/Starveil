import type { Field as FieldDef } from '@/features/resources/schema';
import { Info } from '@phosphor-icons/react';
import { ImageField } from '@/features/settings/ImageField';
import { Select } from './Select';
import { Tooltip } from './Tooltip';

/** 字段标签：文字 + 可选的说明图标（信息图标，不自己画符号）。 */
function FieldLabel({ field }: { field: FieldDef }) {
  return (
    <span className="flex items-center gap-1 text-xs text-fg3">
      {field.label}
      {field.hint ? (
        <Tooltip text={field.hint}>
          <Info aria-label="字段说明" className="size-3.5 shrink-0 cursor-help text-fg3" />
        </Tooltip>
      ) : null}
    </span>
  );
}

/** 表单字段：标签在上、控件统一高度，与表格页共用一套控件样式。 */
export function FieldControl({
  field,
  value,
  onChange,
}: {
  field: FieldDef;
  value: unknown;
  onChange: (v: unknown) => void;
}) {
  const text = value === undefined || value === null ? '' : String(value);
  const type = field.type ?? 'text';

  /*
   * 选项值允许是数字（弹幕状态 0 / 1）：Select 只认字符串，
   * 这里渲染时转成字符串，回写时找回原值，提交给后端仍是数字。
   */
  const options = (field.options ?? []).map((o) => ({ value: String(o.value), label: o.label }));
  const pick = (v: string) => field.options?.find((o) => String(o.value) === v)?.value ?? v;

  if (type === 'switch') {
    const on = value === true || value === '1' || value === 1;
    return (
      <div className="flex items-center justify-between">
        <FieldLabel field={field} />
        <button
          type="button"
          role="switch"
          aria-checked={on}
          onClick={() => onChange(!on)}
          className={`h-5 w-9 shrink-0 rounded-pill transition-colors ${on ? 'bg-lime' : 'bg-tile2'}`}
        >
          <span
            className={`block h-4 w-4 rounded-pill bg-canvas transition-transform ${
              on ? 'translate-x-4' : 'translate-x-0.5'
            }`}
          />
        </button>
      </div>
    );
  }

  /*
   * 图片字段：外层用 div 而不是 label。
   * ImageField 里有一个选图按钮，被 label 包住时点按钮会先聚焦那个输入框，
   * 弹层打开的同时弹出软键盘。
   */
  if (type === 'image') {
    return (
      <div className="flex flex-col gap-1.5">
        <FieldLabel field={field} />
        <ImageField value={text} onChange={(v) => onChange(v)} ariaLabel={field.label} />
      </div>
    );
  }

  return (
    <label className="flex flex-col gap-1.5">
      <FieldLabel field={field} />
      {type === 'select' ? (
        <Select
          value={text}
          options={[{ value: '', label: '—' }, ...options]}
          onChange={(v) => onChange(pick(v))}
          ariaLabel={field.label}
        />
      ) : type === 'textarea' ? (
        <textarea className="ctl" rows={3} value={text} onChange={(e) => onChange(e.target.value)} />
      ) : (
        <input
          className="ctl"
          value={text}
          inputMode={type === 'number' ? 'numeric' : 'text'}
          onChange={(e) => onChange(e.target.value)}
        />
      )}
    </label>
  );
}
