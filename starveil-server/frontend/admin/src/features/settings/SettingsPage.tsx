import { useEffect, useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { useUnsavedGuard } from '@/lib/use-unsaved-guard';
import { Info } from '@phosphor-icons/react';
import { Switch } from '@/components/ui/Switch';
import { Select } from '@/components/ui/Select';
import { Tooltip } from '@/components/ui/Tooltip';
import { PlansEditor } from './PlansEditor';
import { ImageField } from './ImageField';
import { JsonArrayEditor, MultiPicker, PlayerInfoEditor } from './JsonEditors';
import { SETTING_GROUPS, type SettingField } from './schema';
import { ModelCombobox } from './ModelCombobox';
import { LlmApiKeyField } from './LlmApiKeyField';
import { useLlmApiKey } from './useLlmApiKey';

/**
 * 会员体系关闭时要灰掉的键：只有"会员本身"那三项。
 *
 * 付费墙与积分**不能跟着灰**：客户端 TrySeeCopy 写得很清楚，解锁有三种出口——
 * 开通会员 / 积分兑换 / 看广告（core/model/TrySeeRules.kt:88）。
 * 关掉会员只是少了一条出口，积分解锁、广告解锁照常工作，
 * 所以 episode_points / sign_points / watch_points / paywall 等必须保持可编辑。
 */
const MEMBER_KEYS = new Set(['vip_plans', 'user_levels', 'vip_group_id']);

/**
 * 付费墙关着时要灰掉的键：这些都是"拦截之后怎么放行"的配置，
 * 不拦就永远用不上。付费墙开关本身不在集合里。
 */
const PAYWALL_KEYS = new Set(['trysee_minutes', 'cdn_trysee_minutes', 'episode_points']);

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
  // 模型密钥的掩码状态与读写（拆到 useLlmApiKey，页面守 450 行）
  const { apiKey, saveApiKey, clearApiKey } = useLlmApiKey();

  const queryClient = useQueryClient();

  /*
   * 取数交给 react-query：同一份设置被编排页、首页同时读，
   * 缓存与失效由它统一管，不再各页自己 useState+useEffect 打一遍。
   */
  const query = useQuery({ queryKey: ['settings'], queryFn: fetchSettings });

  // 数据到了才铺进可编辑副本：dirty 是用户的改动，不能被每次取数覆盖
  useEffect(() => {
    if (!query.data) return;
    setValues(query.data);
    setDirty({});
    setSecretTouched({});
  }, [query.data]);

  useEffect(() => {
    if (query.error instanceof AuthError) setAuthed(false);
  }, [query.error]);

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
      // 设置同时被编排页与首页读：改完两边一起失效
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ['settings'] }),
        queryClient.invalidateQueries({ queryKey: ['compose'] }),
      ]);
    } catch (err) {
      setError(errorText(err, '保存失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  useAuthGuard(authed);

  // 有未保存改动时，关标签 / 换路由都先问一句
  useUnsavedGuard(Object.keys(changed).length > 0);

  const loadError =
    query.error && !(query.error instanceof AuthError) ? errorText(query.error, '加载失败，请重试') : '';

  /*
   * 会员体系关闭时，会员/付费墙相关的项全部灰掉并禁止编辑——
   * 插件也是这么处理的：关掉会员还让人改套餐价格，改完也不生效，
   * 只会让人以为保存坏了。这里只锁依赖项，开关本身永远可点。
   */
  const memberOff = (dirty.member_enabled ?? values.member_enabled ?? '1') === '0';
  // 付费墙关着时，试看/积分这些一律不生效，跟着灰掉
  const paywallOff = (dirty.paywall_enabled ?? values.paywall_enabled ?? '0') !== '1';
  // 广告平台选 noop 时，TradPlus 那组配置全部不生效，直接灰掉
  const adPlatform = dirty.ad_platform ?? values.ad_platform ?? 'noop';
  const tradplusOff = adPlatform !== 'tradplus';

  /** depVal 取当前生效值（含未保存的改动），给依赖判断用。 */
  const depVal = (key: string) => dirty[key] ?? values[key] ?? '';

  // 分组左导航的选中态：支持 #g-<组名> 锚点跳转并随右侧滚动视口实时高亮。
  const [active, setActive] = useState(SETTING_GROUPS[0]?.title ?? '');
  useEffect(() => {
    const rawHash = decodeURIComponent(window.location.hash.replace(/^#/, ''));
    if (rawHash.startsWith('g-')) {
      const targetTitle = rawHash.slice(2);
      if (SETTING_GROUPS.some((g) => g.title === targetTitle)) {
        setActive(targetTitle);
        requestAnimationFrame(() =>
          document.getElementById(rawHash)?.scrollIntoView({ block: 'start' }),
        );
      }
    }
    const scroller = document.getElementById('settings-scroll');
    if (!scroller) return;
    const onScroll = () => {
      const top = scroller.getBoundingClientRect().top + 16;
      let current = SETTING_GROUPS[0]?.title ?? '';
      for (const g of SETTING_GROUPS) {
        const el = document.getElementById(`g-${g.title}`);
        if (el && el.getBoundingClientRect().top <= top) current = g.title;
      }
      setActive(current);
    };
    scroller.addEventListener('scroll', onScroll, { passive: true });
    return () => scroller.removeEventListener('scroll', onScroll);
  }, []);

  /* 首屏：铺表单骨架，别先渲染一屏空字段再被数据填满 */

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
          {error || loadError ? <span className="text-xs text-tomato">{error || loadError}</span> : null}
          <span className="flex-1" />
          {saved ? <span className="text-xs text-fg3">{saved}</span> : null}
        </div>

        <div id="settings-scroll" className="scroll-stable pane-body">
          <div className="flex flex-col gap-3 p-4">
            {SETTING_GROUPS.map((group) => (
              <section
                key={group.title}
                id={`g-${group.title}`}
                className="scroll-mt-4 rounded-tile bg-tile p-4"
              >
                <div className="flex items-center gap-2">
                  <h3 className="text-sm font-bold tracking-tight text-fg">{group.title}</h3>
                  {group.note ? (
                    <Tooltip text={group.note}>
                      <button
                        type="button"
                        aria-label={`${group.title}说明`}
                        className="grid size-4 place-items-center rounded-full text-fg3 transition-colors hover:text-fg"
                      >
                        <Info className="size-3.5" aria-hidden />
                      </button>
                    </Tooltip>
                  ) : null}
                  <span className="font-mono text-kicker text-fg3">{group.fields.length}</span>
                </div>
                <div className="mt-3 flex flex-col gap-3.5">
                  {sectionsOf(group.fields).map(([section, fields]) => (
                    <div key={section || '_'}>
                      {/* 卡片内分段：广告按位置分开，其余组没有 section 就不出这一行 */}
                      {section ? (
                        <div className="mb-2 flex items-center gap-2">
                          <span className="text-mini font-semibold text-fg2">{section}</span>
                          <span className="h-px flex-1 bg-soft" />
                        </div>
                      ) : null}
                      <div className="grid grid-cols-1 gap-x-8 gap-y-2.5 xl:grid-cols-2">
                        {fields.map((field) => (
                          <Field
                            key={field.key}
                            field={field}
                            value={dirty[field.key] ?? values[field.key] ?? ''}
                            disabled={
                              (memberOff && MEMBER_KEYS.has(field.key)) ||
                              (paywallOff && PAYWALL_KEYS.has(field.key)) ||
                              (tradplusOff && field.key.startsWith('tradplus_')) ||
                              depDisabled(field.key, depVal)
                            }
                            onChange={(v) => setValue(field, v)}
                          />
                        ))}
                      </div>
                      {group.title === 'AI 助手' && section === '模型接入' ? (
                        <div className="mt-2">
                          <LlmApiKeyField state={apiKey} onSave={saveApiKey} onClear={clearApiKey} />
                        </div>
                      ) : null}
                    </div>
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

/** fetchSettings 把 {list:[{key,value}]} 拆成 key→value 的字典。 */
async function fetchSettings(): Promise<Record<string, string>> {
  const res = await api.get<{ list: Row[] }>('settings');
  const out: Record<string, string> = {};
  for (const row of res.list ?? []) out[row.key] = row.value;
  return out;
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

  // 播放器参数是一整块：单独一组、六个带说明的输入，不套「左标签 + 右控件」的行布局。
  if (type === 'player') {
    return (
      <div className={`xl:col-span-2 ${disabled ? 'pointer-events-none opacity-40' : ''}`}>
        <PlayerInfoEditor value={value} onChange={onChange} />
      </div>
    );
  }

  return (
    /* 用 div 不用 label：label 包住整个控件后，点行内任意位置都会激活开关/聚焦输入，
       运营误触率很高。这里只有控件本身可交互。 */
    <div
      className={`flex items-center gap-3 text-xs text-fg3 ${
        disabled ? 'pointer-events-none opacity-40' : ''
      }`}
    >
      {/* 标题只留文字，说明统一挂在标题后的信息图标上；Tooltip 用全局组件。 */}
      <div className="flex shrink-0 items-center gap-1.5">
        <span className="whitespace-nowrap text-xs text-fg3">{field.label}</span>
        {tooltipOf(field) ? (
          <Tooltip text={tooltipOf(field)}>
            <button
              type="button"
              aria-label={`${field.label}说明`}
              className="grid size-3.5 shrink-0 place-items-center rounded-full text-fg3 transition-colors hover:text-fg"
            >
              <Info className="size-3" aria-hidden />
            </button>
          </Tooltip>
        ) : null}
      </div>

      {type === 'switch' ? (
        <Switch
          checked={value === '1'}
          label={field.label}
          onChange={(next) => onChange(next ? '1' : '0')}
        />
      ) : field.key === 'vip_plans' ? (
        <PlansEditor value={value} onChange={onChange} />
      ) : field.key === 'assistant.llm.model' ? (
        <ModelCombobox value={value} onChange={onChange} ariaLabel={field.label} />
      ) : type === 'select' ? (
        <Select
          className="flex-1"
          value={value}
          ariaLabel={field.label}
          options={field.options ?? []}
          onChange={onChange}
        />
      ) : type === 'image' ? (
        <ImageField value={value} onChange={onChange} ariaLabel={field.label} />
      ) : type === 'multi' ? (
        <MultiPicker value={value} options={field.options ?? []} onChange={onChange} />
      ) : type === 'list' ? (
        <JsonArrayEditor value={value} onChange={onChange} />
      ) : type === 'textarea' ? (
        <textarea
          value={value}
          onChange={(e) => onChange(e.target.value)}
          rows={field.rows ?? 2}
          className="min-h-8 flex-1 resize-y rounded-control bg-tile2 px-2 py-1 text-sm text-fg outline-none"
        />
      ) : (
        <input
          type={type === 'secret' ? 'password' : 'text'}
          inputMode={type === 'number' ? 'numeric' : 'text'}
          value={value}
          placeholder={type === 'secret' ? '留空表示不修改' : field.placeholder ?? ''}
          onChange={(e) => onChange(e.target.value)}
          className="h-(--sf-control-height) min-w-0 flex-1 rounded-control bg-tile2 px-2 text-sm text-fg outline-none"
        />
      )}
    </div>
  );
}

/**
 * tooltipOf 拼悬浮解读：一句话说清"改这个会动到客户端哪里"。
 *
 * 卡片里不放长文案——111 个键每个挂一段说明会把页面撑成说明书，
 * 所以统一挂悬浮：hint 在前（行为说明），CLIENT_HINTS 在后（客户端落点）。
 */
/**
 * tooltipOf 只给"标题说不清"的字段出气泡。
 *
 * 之前给每个键都挂一段说明，结果满屏虚线下划、悬浮全是复读标签——
 * 现在只有 schema 里显式写了 hint 的字段才有提示，其余一律干净。
 */
function tooltipOf(field: SettingField): string {
  return field.hint ?? '';
}

/**
 * depDisabled 判断某个字段是否该跟着它的"总开关"一起灰掉。
 *
 * 规则都来自实际行为：主开关关着时，下面这些值填了也不生效，
 * 留着可编辑只会让人以为改坏了。
 */
function depDisabled(key: string, val: (key: string) => string): boolean {
  // CDN 关：签名模式/域名/密钥/失效序号都不参与下发
  if (key.startsWith('cdn_') && key !== 'cdn_enabled' && val('cdn_enabled') !== '1') return true;
  // 设备恢复关：盐留着也没用
  if (key === 'device_recovery_salt' && val('device_recovery') !== '1') return true;
  // 注册不需要短信验证：短信网关、有效期、每日上限都不参与
  if (
    (key === 'sms_http_url' || key === 'sms_ttl_seconds' || key === 'sms_daily_limit') &&
    val('register_require_sms') !== '1'
  ) {
    return true;
  }
  /*
   * 广告平台选 noop（自建素材）：SDK 相关的一切都不参与——
   * 广告位 id（ad_slot_*）、SSV 密钥、启动页 HTML、SDK AppID。
   * 图片/标题/跳转/时长这些自建素材仍然要填，不能一起灰。
   */
  if (val('ad_platform') !== 'tradplus') {
    if (
      key === 'ad_ssv_secret' ||
      key === 'ad_startup_html' ||
      key === 'ad_sdk_appid' ||
      key.startsWith('ad_slot_')
    ) {
      return true;
    }
  }
  return false;
}

/** sectionsOf 按 section 把字段分组，保持出现顺序；没有 section 的归到空标题组。 */
function sectionsOf(fields: SettingField[]): [string, SettingField[]][] {
  const out: [string, SettingField[]][] = [];
  for (const field of fields) {
    const key = field.section ?? '';
    const last = out[out.length - 1];
    if (last && last[0] === key) last[1].push(field);
    else out.push([key, [field]]);
  }
  return out;
}

/**
 * 其余字段的落点说明。约定：
 * - `客户端：` 该值在 App 的哪个页面/位置生效
 * - `服务端：` 只影响后端行为，App 看不到
 * 一句话说完，不重复字段名——气泡是补充，不是复读。
 */
