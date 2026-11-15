import { useCallback, useEffect, useMemo, useState } from 'react';
import { ApiError, AuthError, api } from '@/lib/api';
import { useAuthGuard } from '@/lib/auth-guard';
import { Switch } from '@/components/ui/Switch';
import { Tooltip } from '@/components/ui/Tooltip';
import { PlansEditor } from './PlansEditor';
import { JsonArrayEditor, KeyValueEditor, MultiPicker } from './JsonEditors';
import { SETTING_GROUPS, type SettingField } from './schema';

/**
 * 会员体系关闭时要灰掉的键：套餐、会员组、付费墙、短剧自签、单集积分、签到/观看奖励。
 * 开关本身（member_enabled）不在集合里，否则关掉之后再也点不开。
 */
const MEMBER_KEYS = new Set([
  'vip_plans',
  'user_levels',
  'vip_group_id',
  'paywall',
  'shortplay_self_sign',
  'shortplay_sign_key',
  'episode_points',
  'checkin_points',
  'watch_reward',
  'watch_reward_step',
  'share_reward',
]);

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

  useAuthGuard(authed);

  /*
   * 会员体系关闭时，会员/付费墙相关的项全部灰掉并禁止编辑——
   * 插件也是这么处理的：关掉会员还让人改套餐价格，改完也不生效，
   * 只会让人以为保存坏了。这里只锁依赖项，开关本身永远可点。
   */
  const memberOff = (dirty.member_enabled ?? values.member_enabled ?? '1') === '0';

  // 分组左导航的选中态：跟随右侧滚动位置，不只是点击那一下
  const [active, setActive] = useState(SETTING_GROUPS[0]?.title ?? '');
  useEffect(() => {
    const scroller = document.getElementById('settings-scroll');
    if (!scroller) return;
    const onScroll = () => {
      const top = scroller.scrollTop + 16;
      let current = SETTING_GROUPS[0]?.title ?? '';
      for (const g of SETTING_GROUPS) {
        const el = document.getElementById(`g-${g.title}`);
        if (el && el.offsetTop <= top) current = g.title;
      }
      setActive(current);
    };
    scroller.addEventListener('scroll', onScroll, { passive: true });
    return () => scroller.removeEventListener('scroll', onScroll);
  }, []);

  return (
    <div className="grid min-h-0 flex-1 grid-cols-[200px_minmax(0,1fr)] gap-3">
      {/* 左：分组导航。111 个键平铺一屏太长，用锚点跳转比滚动找更省事 */}
      <aside className="scroll-stable flex min-h-0 flex-col gap-1 overflow-auto rounded-tile bg-tile p-2.5">
        <span className="px-2 pb-2 text-sm font-bold tracking-tight text-fg">设置分组</span>
        {SETTING_GROUPS.map((group) => (
          <button
            key={group.title}
            type="button"
            aria-current={active === group.title}
            onClick={() => {
              setActive(group.title);
              document.getElementById(`g-${group.title}`)?.scrollIntoView({ block: 'start' });
            }}
            className={`flex items-center gap-2 rounded-control px-2 py-2 text-left text-sm transition-colors ${
              active === group.title
                ? 'bg-tile2 font-semibold text-fg'
                : 'font-medium text-fg2 hover:bg-tile2 hover:text-fg'
            }`}
          >
            <span
              aria-hidden
              className={`h-3 w-0.5 shrink-0 rounded-pill ${active === group.title ? 'bg-lime' : 'bg-transparent'}`}
            />
            <span className="min-w-0 flex-1 truncate">{group.title}</span>
            <span className="font-mono text-micro text-fg3">{group.fields.length}</span>
          </button>
        ))}
      </aside>

      <section className="flex min-h-0 flex-col overflow-hidden rounded-tile bg-tile">
        <div className="pane-head">
          <div className="flex flex-col gap-1">
            <span className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">Settings</span>
            <h2 className="text-base font-bold tracking-tight text-fg">站点设置</h2>
          </div>
          <span className="badge ml-2">{Object.keys(changed).length} 项待保存</span>
          {error ? <span className="text-xs text-tomato">{error}</span> : null}
          <span className="flex-1" />
          {saved ? <span className="text-xs text-fg3">{saved}</span> : null}
        </div>

        <div id="settings-scroll" className="scroll-stable pane-body">
          <div className="flex flex-col gap-3 p-4">
            {SETTING_GROUPS.map((group) => (
              <section
                key={group.title}
                id={`g-${group.title}`}
                className="scroll-mt-4 rounded-tile bg-tile2 p-4"
              >
                <div className="flex items-baseline gap-2">
                  <h3 className="text-sm font-bold tracking-tight text-fg">{group.title}</h3>
                  <span className="font-mono text-kicker text-fg3">{group.fields.length}</span>
                </div>
                <div className="mt-3 grid grid-cols-1 gap-x-8 gap-y-2.5 xl:grid-cols-2">
                  {group.fields.map((field) => (
                    <Field
                      key={field.key}
                      field={field}
                      value={dirty[field.key] ?? values[field.key] ?? ''}
                      disabled={memberOff && MEMBER_KEYS.has(field.key)}
                      onChange={(v) => setValue(field, v)}
                    />
                  ))}
                </div>
              </section>
            ))}
          </div>
        </div>

        <div className="pane-foot">
          <span className="text-xs text-fg3">敏感项留空表示不修改</span>
          <span className="flex-1" />
          <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void save()}>
            {busy ? '保存中…' : '保存'}
          </button>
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
  disabled,
}: {
  field: SettingField;
  value: string;
  onChange: (v: string) => void;
  disabled?: boolean;
}) {
  const type = field.type ?? 'text';

  return (
    <label
      className={`flex items-center gap-3 text-xs text-fg3 ${
        disabled ? 'pointer-events-none opacity-40' : ''
      }`}
    >
      {/* Tooltip 必须包在裁剪容器外层：span 上的 truncate 会 overflow:hidden，
          气泡画在里面会被直接裁掉（这就是"悬浮没反应"的原因） */}
      <Tooltip text={tooltipOf(field)}>
        <span className="w-40 shrink-0 cursor-help truncate border-b border-dotted border-b-fg3/40 text-xs text-fg3">
          {field.label}
        </span>
      </Tooltip>

      {type === 'switch' ? (
        <Switch
          checked={value === '1'}
          label={field.label}
          onChange={(next) => onChange(next ? '1' : '0')}
        />
      ) : field.key === 'vip_plans' ? (
        <PlansEditor value={value} onChange={onChange} />
      ) : type === 'multi' ? (
        <MultiPicker value={value} options={field.options ?? []} onChange={onChange} />
      ) : type === 'kv' ? (
        <KeyValueEditor value={value} onChange={onChange} />
      ) : type === 'list' ? (
        <JsonArrayEditor value={value} onChange={onChange} />
      ) : type === 'textarea' ? (
        <textarea
          value={value}
          onChange={(e) => onChange(e.target.value)}
          rows={2}
          placeholder={field.hint ?? ''}
          className="min-h-8 flex-1 rounded-control bg-tile px-2 py-1 text-sm text-fg outline-none"
        />
      ) : (
        <input
          type={type === 'secret' ? 'password' : 'text'}
          inputMode={type === 'number' ? 'numeric' : 'text'}
          value={value}
          placeholder={type === 'secret' ? '留空表示不修改' : ''}
          onChange={(e) => onChange(e.target.value)}
          className="h-(--sf-control-height) min-w-0 flex-1 rounded-control bg-tile px-2 text-sm text-fg outline-none"
        />
      )}
    </label>
  );
}

/**
 * tooltipOf 拼悬浮解读：一句话说清"改这个会动到客户端哪里"。
 *
 * 卡片里不放长文案——111 个键每个挂一段说明会把页面撑成说明书，
 * 所以统一挂悬浮：hint 在前（行为说明），CLIENT_HINTS 在后（客户端落点）。
 */
function tooltipOf(field: SettingField): string {
  const parts = [field.hint, CLIENT_HINTS[field.key]].filter(Boolean);
  return parts.length > 0 ? parts.join(' · ') : field.label;
}

/** 客户端落点：按字段写清楚它出现在哪个页面/哪个位置。 */
const CLIENT_HINTS: Record<string, string> = {
  site_name: '客户端：启动页与「我的」顶部的站点名',
  site_url: '客户端：分享链接与 H5 回跳用的站点地址',
  site_logo: '客户端：启动页 logo 与关于页',
  app_theme_ui: '客户端：整体皮肤档位（1–5），影响配色与圆角',
  vip_group_id: '客户端：会员中心判定哪些用户算会员',
  member_enabled: '客户端：关掉后会员页与底栏会员入口一起消失',
  paywall: '客户端：播放页是否按集收费',
  episode_points: '客户端：播放页解锁下一集要扣多少积分',
  checkin_points: '客户端：「我的 · 签到」每次给多少积分',
  watch_reward: '客户端：观看奖励弹窗的积分数量',
  login_modes: '客户端：登录页可用的按钮',
  register_modes: '客户端：注册页可用的方式',
  register_require_sms: '客户端：注册页是否必须走短信验证码',
  device_recovery: '客户端：重装后能否用设备锚找回账号',
  sms_ttl_seconds: '客户端：验证码倒计时秒数',
  collect_concurrency: '服务端：采集并发，与客户端无关',
  collect_timeout_seconds: '服务端：单次采集超时，与客户端无关',
};
