/**
 * JsonEditors：把"要人肉写 JSON"的设置项换成能点的控件。
 *
 * 后台设置里 login_modes / register_modes 是字符串数组、player_info 是对象，
 * 之前直接甩一个 `["device","password"]` / `{}` 让人改——运营看不懂，
 * 改错一个引号整站就起不来。这里按字段类型给两种友好编辑器，
 * 落库仍然是原来的 JSON 字符串，服务端不用改。
 */
import { Select } from '@/components/ui/Select';

/** 解析数组，脏数据回落空数组。 */
function parseArray(raw: string): string[] {
  try {
    const v = JSON.parse(raw || '[]');
    return Array.isArray(v) ? v.map(String) : [];
  } catch {
    return [];
  }
}

/** MultiPicker 多选胶囊：至少保留一项，全取消会让客户端没有登录方式。 */
export function MultiPicker({
  value,
  options,
  onChange,
}: {
  value: string;
  options: { value: string; label: string }[];
  onChange: (v: string) => void;
}) {
  const picked = parseArray(value);

  const toggle = (code: string) => {
    const next = picked.includes(code) ? picked.filter((x) => x !== code) : [...picked, code];
    if (next.length === 0) return;
    onChange(JSON.stringify(next));
  };

  return (
    <div className="flex flex-1 flex-wrap items-center gap-1.5">
      {options.map((o) => {
        const on = picked.includes(o.value);
        return (
          <button
            key={o.value}
            type="button"
            aria-pressed={on}
            onClick={() => toggle(o.value)}
            className={`rounded-pill px-2.5 py-1 text-mini transition-colors ${
              on ? 'bg-lime font-semibold text-ink' : 'bg-soft text-fg2 hover:text-fg'
            }`}
          >
            {o.label}
          </button>
        );
      })}
      {picked.length === 0 ? <span className="text-kicker text-tomato">至少选一项</span> : null}
    </div>
  );
}

/** 解析对象，非对象一律当空。 */
function parseObject(raw: string): Record<string, string> {
  try {
    const v = JSON.parse(raw || '{}');
    if (!v || typeof v !== 'object' || Array.isArray(v)) return {};
    const out: Record<string, string> = {};
    for (const [k, val] of Object.entries(v)) out[k] = String(val ?? '');
    return out;
  } catch {
    return {};
  }
}

const COMMON_KEYS = [
  { value: 'parse', label: 'parse' },
  { value: 'features', label: 'features' },
  { value: 'issethead', label: 'issethead' },
  { value: 'headers', label: 'headers' },
  { value: 'hongguo', label: 'hongguo' },
  { value: 'hongguo_match', label: 'hongguo_match' },
];

/** KeyValueEditor 对象编辑：一行一个键值，键用下拉（可自定义）。 */
export function KeyValueEditor({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const obj = parseObject(value);
  const rows = Object.entries(obj);
  const emit = (next: Record<string, string>) => onChange(JSON.stringify(next));

  return (
    <div className="flex flex-1 flex-col gap-1.5">
      {rows.length === 0 ? <p className="text-kicker text-fg3">还没有配置项，点下面新增</p> : null}
      {rows.map(([k, v]) => (
        <div key={k} className="flex items-center gap-1.5">
          <span className="w-28 shrink-0 truncate font-mono text-kicker text-fg3">{k}</span>
          <input
            value={v}
            aria-label={k}
            onChange={(e) => emit({ ...obj, [k]: e.target.value })}
            className="h-7 min-w-0 flex-1 rounded-control bg-tile2 px-2 text-mini text-fg outline-none"
          />
          <button
            type="button"
            aria-label={`删除 ${k}`}
            onClick={() => {
              const next = { ...obj };
              delete next[k];
              emit(next);
            }}
            className="row-act row-act-danger px-1"
          >
            ×
          </button>
        </div>
      ))}
      <div className="flex items-center gap-1.5">
        <Select
          className="w-28"
          value=""
          placeholder="+ 键"
          options={COMMON_KEYS.filter((o) => !(o.value in obj))}
          ariaLabel="新增键"
          onChange={(k) => emit({ ...obj, [k]: '' })}
        />
        <span className="text-kicker text-fg3">选一个键名即可新增</span>
      </div>
    </div>
  );
}

/**
 * JsonArrayEditor 用户等级这类"数组里放对象"的字段：
 * 没有稳定 schema，所以退一步——一行一项，`名称=值` 逗号分隔，仍存 JSON。
 */
export function JsonArrayEditor({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const items = parseArray(value);
  const rows = items.map((s) => String(s));
  return (
    <div className="flex flex-1 flex-col gap-1.5">
      {rows.length === 0 ? <p className="text-kicker text-fg3">还没有等级，点下面新增</p> : null}
      {rows.map((item, i) => (
        <div key={`${item}-${i}`} className="flex items-center gap-1.5">
          <input
            value={item}
            aria-label={`第 ${i + 1} 项`}
            onChange={(e) => onChange(JSON.stringify(rows.map((x, idx) => (idx === i ? e.target.value : x))))}
            className="h-7 min-w-0 flex-1 rounded-control bg-tile2 px-2 text-mini text-fg outline-none"
          />
          <button
            type="button"
            aria-label={`删除第 ${i + 1} 项`}
            onClick={() => onChange(JSON.stringify(rows.filter((_, idx) => idx !== i)))}
            className="row-act row-act-danger px-1"
          >
            ×
          </button>
        </div>
      ))}
      <button
        type="button"
        className="row-act self-start"
        onClick={() => onChange(JSON.stringify([...rows, '']))}
      >
        + 增加一项
      </button>
    </div>
  );
}
