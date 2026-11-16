import type { Field as FieldDef } from '@/features/resources/schema';
import { Select } from './Select';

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
        <span className="text-xs text-fg2">{field.label}</span>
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

  return (
    <label className="flex flex-col gap-1.5">
      <span className="text-xs text-fg3">{field.label}</span>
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
