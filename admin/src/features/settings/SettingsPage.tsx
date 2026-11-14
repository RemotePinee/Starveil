import { useCallback, useEffect, useMemo, useState } from 'react';
import { LoginPage } from '@/features/auth/LoginPage';
import { ApiError, AuthError, api } from '@/lib/api';
import { SETTING_GROUPS, type SettingField } from './schema';

type Row = { key: string; value: string };

/** 站点设置：按 schema 分组渲染，只提交被改过的键。 */
export function SettingsPage() {
  const [authed, setAuthed] = useState(true);
  const [values, setValues] = useState<Record<string, string>>({});
  const [dirty, setDirty] = useState<Record<string, string>>({});
  const [secretTouched, setSecretTouched] = useState<Record<string, boolean>>({});
  const [error, setError] = useState('');
  const [saved, setSaved] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const res = await api.get<{ list: Row[] }>('settings');
      const next: Record<string, string> = {};
      for (const row of res.list ?? []) next[row.key] = row.value;
      setValues(next);
      setDirty({});
      setSecretTouched({});
      setAuthed(true);
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(err instanceof ApiError ? err.message : '加载失败');
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  function setValue(field: SettingField, value: string) {
    setDirty((d) => ({ ...d, [field.key]: value }));
    if (field.type === 'secret') setSecretTouched((s) => ({ ...s, [field.key]: true }));
  }

  const changed = useMemo(() => {
    const out: Record<string, string> = {};
    for (const [key, value] of Object.entries(dirty)) {
      // 敏感项未动过就不提交，避免空串把线上密钥清掉
      if (!secretTouched[key] && isSecret(key)) continue;
      if (values[key] === value) continue;
      out[key] = value;
    }
    return out;
  }, [dirty, secretTouched, values]);

  async function save() {
    if (Object.keys(changed).length === 0) {
      setSaved('没有修改');
      return;
    }
    setBusy(true);
    setError('');
    try {
      await api.put('settings', { items: changed });
      setSaved(`已保存 ${Object.keys(changed).length} 项`);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '保存失败');
    } finally {
      setBusy(false);
    }
  }

  if (!authed) return <LoginPage onSuccess={() => void load()} />;

  return (
    <div className="bento">
      <section className="flex min-h-0 flex-col lg:col-span-12">
        <div className="flex items-center gap-3">
          <h2 className="text-sm font-semibold text-fg2">站点设置</h2>
          <span className="font-mono text-xs text-fg3">
            {Object.keys(changed).length} 项待保存
          </span>
          <span className="flex-1" />
          {saved ? <span className="text-xs text-fg3">{saved}</span> : null}
          <button
            type="button"
            onClick={() => void save()}
            disabled={busy}
            className="h-7 rounded-pill bg-lime px-4 text-sm font-bold text-ink disabled:opacity-40"
          >
            {busy ? '保存中…' : '保存'}
          </button>
        </div>

        {error ? (
          <p className="mt-2 rounded-chip bg-tomato px-2 py-1 text-xs text-ink">{error}</p>
        ) : null}

        <div className="mt-3 grid min-h-0 flex-1 grid-cols-1 gap-3 overflow-y-auto pr-1 xl:grid-cols-2">
          {SETTING_GROUPS.map((group) => (
            <section key={group.title} className="rounded-tile bg-tile p-4">
              <h3 className="text-sm font-bold text-fg">{group.title}</h3>
              <div className="mt-3 flex flex-col gap-2">
                {group.fields.map((field) => (
                  <Field
                    key={field.key}
                    field={field}
                    value={dirty[field.key] ?? values[field.key] ?? ''}
                    onChange={(v) => setValue(field, v)}
                  />
                ))}
              </div>
            </section>
          ))}
        </div>
      </section>
    </div>
  );
}

function isSecret(key: string): boolean {
  return /secret|sign_key|salt|_sdk_appid/.test(key);
}

function Field({
  field,
  value,
  onChange,
}: {
  field: SettingField;
  value: string;
  onChange: (v: string) => void;
}) {
  const type = field.type ?? 'text';

  return (
    <label className="flex items-center gap-3 text-xs text-fg3">
      <span className="w-40 shrink-0 truncate" title={field.hint ?? field.label}>
        {field.label}
      </span>

      {type === 'switch' ? (
        <button
          type="button"
          role="switch"
          aria-checked={value === '1'}
          onClick={() => onChange(value === '1' ? '0' : '1')}
          className={`h-5 w-9 shrink-0 rounded-pill transition-colors ${
            value === '1' ? 'bg-lime' : 'bg-tile2'
          }`}
        >
          <span
            className={`block h-4 w-4 rounded-pill bg-canvas transition-transform ${
              value === '1' ? 'translate-x-4' : 'translate-x-0.5'
            }`}
          />
        </button>
      ) : type === 'textarea' ? (
        <textarea
          value={value}
          onChange={(e) => onChange(e.target.value)}
          rows={2}
          className="min-h-8 flex-1 rounded-control bg-tile2 px-2 py-1 text-sm text-fg outline-none"
        />
      ) : (
        <input
          type={type === 'secret' ? 'password' : 'text'}
          inputMode={type === 'number' ? 'numeric' : 'text'}
          value={value}
          placeholder={type === 'secret' ? '留空表示不修改' : ''}
          onChange={(e) => onChange(e.target.value)}
          className="h-8 min-w-0 flex-1 rounded-control bg-tile2 px-2 text-sm text-fg outline-none"
        />
      )}
    </label>
  );
}
