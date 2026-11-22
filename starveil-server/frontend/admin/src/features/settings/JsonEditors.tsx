/**
 * JsonEditors：把"要人肉写 JSON"的设置项换成能点的控件。
 *
 * 后台设置里 login_modes / register_modes 是字符串数组、player_info 是对象，
 * 之前直接甩一个 `["device","password"]` / `{}` 让人改——运营看不懂，
 * 改错一个引号整站就起不来。这里按字段类型给对应的友好编辑器，
 * 落库仍然是原来的 JSON 字符串，服务端不用改。
 */
import { Select } from '@/components/ui/Select';
import { Tooltip } from '@/components/ui/Tooltip';
import { Info } from '@phosphor-icons/react';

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

/**
 * PlayerInfoEditor 播放与解析：player_info 的六个已知键。
 *
 * 键名（parse2/features/...）是客户端写死的，不能改；这里只换成人话标签，
 * 并把最容易配错的几项（解析接口、红果开关）放在显眼位置。
 * 未知键原样保留，避免旧配置被这次改版吃掉。
 */
const PLAYER_ITEMS: {
  key: string;
  label: string;
  hint: string;
  placeholder?: string;
  textarea?: boolean;
  switch?: boolean;
  full?: boolean;
}[] = [
  {
    key: 'parse2',
    label: '解析接口地址',
    hint: '需解析的线路会把播放地址拼在它后面；只填一个接口地址时也放这里',
    placeholder: 'https://jx.example.com/?url=',
    full: true,
  },
  {
    key: 'features',
    label: '直链特征',
    hint: '逗号分隔。命中这些特征（如 m3u8、mp4）的地址直接播放，不走解析',
    placeholder: 'm3u8,mp4',
  },
  {
    key: 'issethead',
    label: '需要请求头的域名',
    hint: '逗号分隔的域名。命中时播放请求附带下面的请求头，解决防盗链 403',
    placeholder: 'example.com',
  },
  {
    key: 'headers',
    label: '播放请求头',
    hint: '双竖线分隔，每项「键=>值」；例如 Referer=>https://example.com||User-Agent=>Mozilla/5.0',
    placeholder: 'Referer=>https://example.com||User-Agent=>Mozilla/5.0',
    textarea: true,
    full: true,
  },
  {
    key: 'hongguo',
    label: '红果解密',
    hint: '开启后，命中匹配规则里的片段就交给 App 解密；网页端只提示「仅 App 可播」',
    switch: true,
  },
  {
    key: 'hongguo_match',
    label: '红果地址匹配',
    hint: '逗号分隔的片段；播放地址包含任意一条就走红果解密，如 example.com/path/',
    placeholder: 'example.com/path/',
  },
];

export function PlayerInfoEditor({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const obj = parseObject(value);
  const emit = (patch: Record<string, string>) => {
    onChange(JSON.stringify({ ...obj, ...patch }));
  };

  return (
    <div className="flex flex-col gap-4">
      <p className="text-mini leading-relaxed text-fg3">
        全局兜底参数，决定「片源怎么播」；每条线路自己的解析方式在「内容 → 播放器」里配。
        留空即按直链播放。
      </p>
      <div className="grid grid-cols-1 gap-x-6 gap-y-4 xl:grid-cols-2">
        {PLAYER_ITEMS.map((item) => {
          const id = `player-${item.key}`;
          return (
            <div key={item.key} className={item.full ? 'xl:col-span-2' : ''}>
              <div className="flex items-center gap-2">
                <label htmlFor={id} className="text-xs font-medium text-fg2">
                  {item.label}
                </label>
                <Tooltip text={item.hint}>
                  <button
                    type="button"
                    aria-label={`${item.label}说明`}
                    className="grid size-3.5 place-items-center rounded-full text-fg3 transition-colors hover:text-fg"
                  >
                    <Info className="size-3" aria-hidden />
                  </button>
                </Tooltip>
              </div>
              {item.switch ? (
                <Select
                  id={id}
                  className="mt-1.5 w-full"
                  value={obj.hongguo === '1' ? '1' : '0'}
                  options={[
                    { value: '1', label: '开启' },
                    { value: '0', label: '关闭' },
                  ]}
                  ariaLabel={item.label}
                  onChange={(v) => emit({ hongguo: v })}
                />
              ) : item.textarea ? (
                <textarea
                  id={id}
                  value={obj[item.key] ?? ''}
                  placeholder={item.placeholder}
                  rows={2}
                  onChange={(e) => emit({ [item.key]: e.target.value })}
                  className="mt-1.5 min-h-14 w-full rounded-control bg-tile2 px-2.5 py-1.5 text-sm text-fg outline-none"
                />
              ) : (
                <input
                  id={id}
                  value={obj[item.key] ?? ''}
                  placeholder={item.placeholder}
                  onChange={(e) => emit({ [item.key]: e.target.value })}
                  className="mt-1.5 h-(--sf-control-height) w-full rounded-control bg-tile2 px-2.5 text-sm text-fg outline-none"
                />
              )}
            </div>
          );
        })}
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
