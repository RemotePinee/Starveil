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
const PAYWALL_KEYS = new Set([
  'trysee_minutes',
  'cdn_trysee_minutes',
  'episode_points',
  'shortplay_legacy_client_sign',
  'shortplay_sign_secret',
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
  // 付费墙关着时，试看/积分这些一律不生效，跟着灰掉
  const paywallOff = (dirty.paywall_enabled ?? values.paywall_enabled ?? '0') !== '1';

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
                      disabled={
                        (memberOff && MEMBER_KEYS.has(field.key)) ||
                        (paywallOff && PAYWALL_KEYS.has(field.key))
                      }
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
        <span
          className={`w-40 shrink-0 truncate text-xs text-fg3 ${
            tooltipOf(field) ? 'cursor-help border-b border-dotted border-b-fg3/40' : ''
          }`}
        >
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
  // 没写解读就不出气泡：把标签原样再显示一遍等于没提示，反而碍事
  const parts = [field.hint, CLIENT_HINTS[field.key], SERVER_HINTS[field.key]].filter(Boolean);
  return parts.join(' · ');
}

/**
 * 其余字段的落点说明。约定：
 * - `客户端：` 该值在 App 的哪个页面/位置生效
 * - `服务端：` 只影响后端行为，App 看不到
 * 一句话说完，不重复字段名——气泡是补充，不是复读。
 */
const SERVER_HINTS: Record<string, string> = {
  site_icp: '客户端：关于页底部备案号',
  site_keywords: '客户端：分享卡片的站点标签',
  site_description: '客户端：分享卡片描述',
  shortplay_type_id: '客户端：剧场页短剧列表取哪个分类',
  shortplay_search_type_id: '客户端：短剧搜索限定在这个分类',
  shortplay_tab_type_ids: '客户端：剧场顶部 tab 的分类 id 列表',
  ui_home_data: '客户端：首页卡片列数（2 或 3）',
  app_force_login: '客户端：未登录时直接弹登录，不进首页',
  app_detail_autoplay: '客户端：进详情页是否自动起播',
  paywall_enabled: '客户端：播放页是否按集收费',
  shortplay_legacy_client_sign: '客户端：短剧旧签名开关，仅兼容用',
  shortplay_sign_secret: '服务端：短剧地址签名密钥，App 不落库',
  sign_points: '客户端：「我的 · 签到」每次给多少积分',
  watch_points: '客户端：观看奖励发放的积分总量',
  view_seconds_award_step: '客户端：看多久记一次观看奖励',
  share_points: '客户端：分享成功后奖励多少积分',
  gold_per_yuan: '服务端：金币与人民币换算，提现退款按它算',
  withdraw_min_yuan: '客户端：提现页最低金额校验',
  cdn_enabled: '客户端：播放地址是否走 CDN 签名',
  cdn_sign_type: '服务端：CDN 签名算法（腾讯云等）',
  cdn_domain: '客户端：播放地址使用的 CDN 域名',
  cdn_sign_key: '服务端：CDN 签名密钥，不回显',
  cdn_trysee_minutes: 'CDN 版试看：按这个分钟数签发地址，到点 CDN 直接 403，抓包也拿不到更长的片子（需开启 CDN）',
  cdn_sign_rev: '地址泄露时 +1：所有旧签名地址立即失效，App 下次播放自动换新',
  trysee_minutes: '普通试看：下发完整地址，客户端到分钟数自己停——抓包能拿到全集，只在没开 CDN 时用；填 0 = 不给看',
  login_default: '客户端：登录页默认选中的方式',
  sms_http_url: '服务端：短信网关地址，App 不感知',
  sms_daily_limit: '服务端：同一号码每日短信上限',
  session_secret: '服务端：会话签名密钥，改了全员重登',
  share_url: '客户端：分享出去落地页地址',
  pay_tip_msg: '客户端：支付页顶部提示文案',
  pay_tip_url: '客户端：支付页提示里的跳转地址',
  agreement_url: '客户端：注册页用户协议链接',
  privacy_url: '客户端：注册页隐私政策链接',
  detail_comment: '客户端：详情页是否显示评论区',
  detail_recommend: '客户端：详情页是否显示相关推荐',
  detail_score: '客户端：详情页是否显示评分',
  search_hot: '客户端：搜索页热词（逗号分隔）',
  ad_enabled: '客户端：广告总开关',
  ad_platform: '客户端：走自建广告还是 TradPlus',
  ad_consent_text: '客户端：首次启动的隐私同意文案',
  ad_ssv_secret: '服务端：广告 SSV 回调校验密钥',
  ad_slot_splash: '客户端：开屏广告位 id',
  ad_splash_image: '客户端：开屏图（没有视频时用）',
  ad_splash_title: '客户端：开屏广告标题',
  ad_splash_url: '客户端：点开屏跳转的地址',
  ad_splash_seconds: '客户端：开屏倒计时秒数',
  ad_slot_feed: '客户端：信息流广告位 id',
  ad_feed_image: '客户端：信息流广告图',
  ad_feed_title: '客户端：信息流广告标题',
  ad_feed_subtitle: '客户端：信息流广告副标题',
  ad_feed_url: '客户端：信息流广告跳转地址',
  ad_feed_seconds: '客户端：信息流广告展示秒数',
  ad_feed_interval: '客户端：每几条内容插一条广告',
  ad_slot_pause: '客户端：暂停广告位 id',
  ad_pause_image: '客户端：暂停时盖在画面上的图',
  ad_pause_title: '客户端：暂停广告标题',
  ad_pause_url: '客户端：暂停广告跳转地址',
  ad_pause_seconds: '客户端：暂停广告最短展示秒数',
  ad_slot_reward: '客户端：激励视频广告位 id',
  ad_reward_video: '客户端：激励视频地址',
  ad_reward_image: '客户端：激励视频封面',
  ad_reward_title: '客户端：激励弹窗标题',
  ad_reward_url: '客户端：激励完成后的跳转地址',
  ad_reward_seconds: '客户端：看多久算完成激励',
  ad_slot_banner: '客户端：横幅广告位 id',
  ad_banner_image: '客户端：横幅图',
  ad_banner_title: '客户端：横幅标题',
  ad_banner_url: '客户端：横幅点击跳转',
  ad_sdk_appid: '客户端：广告 SDK 的 app id',
  ad_startup_html: '客户端：启动页注入的 HTML',
  tradplus_app_id: '客户端：TradPlus 应用 id',
  tradplus_splash: '客户端：TradPlus 开屏位 id',
  tradplus_feed: '客户端：TradPlus 信息流位 id',
  tradplus_pause: '客户端：TradPlus 暂停位 id',
  tradplus_banner: '客户端：TradPlus 横幅位 id',
  tradplus_reward: '客户端：TradPlus 激励位 id',
  collect_user_agent: '服务端：采集请求 UA',
  collect_concurrency: '服务端：采集并发数',
  collect_interval_minutes: '服务端：采集任务间隔（分钟）',
  collect_timeout_seconds: '服务端：单次采集超时（秒）',
  pay_enabled: '客户端：支付总开关，关掉后只显示提示',
  pay_notify_base: '服务端：支付回调根地址，易支付后台填它',
  pay_order_ttl_minutes: '服务端：订单多少分钟后自动关单',
  vip_plans: '客户端：会员中心可买的套餐列表',
  user_levels: '客户端：会员等级展示顺序',
  player_info: '客户端：播放解析额外参数（一般不用改）',
  device_recovery_salt: '服务端：设备找回盐，改了旧设备锚全部失效',
  cdn_sign_key2: '服务端：备用 CDN 密钥',
};

/** 客户端落点：按字段写清楚它出现在哪个页面/哪个位置。 */
const CLIENT_HINTS: Record<string, string> = {
  site_name: '客户端：启动页与「我的」顶部的站点名',
  site_url: '客户端：分享链接与 H5 回跳用的站点地址',
  site_logo: '客户端：启动页 logo 与关于页',
  app_theme_ui: '客户端：整体皮肤档位（1–5），影响配色与圆角',
  vip_group_id: '客户端：会员中心判定哪些用户算会员',
  member_enabled: '客户端：关掉后会员页与底栏会员入口一起消失',
  paywall: '客户端：播放页是否按集收费',
  episode_points: '按集收费：需要解锁的每一集都扣这么多积分（不是只扣下一集）；填 0 = 解锁不花积分，用户点一下就能开',
  checkin_points: '「我的 · 签到」每签一次给多少积分',
  watch_reward: '客户端：观看奖励弹窗的积分数量',
  login_modes: '客户端：登录页可用的按钮',
  register_modes: '客户端：注册页可用的方式',
  register_require_sms: '客户端：注册页是否必须走短信验证码',
  device_recovery: '客户端：重装后能否用设备锚找回账号',
  sms_ttl_seconds: '客户端：验证码倒计时秒数',
  collect_concurrency: '服务端：采集并发，与客户端无关',
  collect_timeout_seconds: '服务端：单次采集超时，与客户端无关',
};
