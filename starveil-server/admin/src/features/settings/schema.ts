/**
 * 设置页字段表：与 migrations/0007_settings_seed.sql 的键一一对应。
 *
 * 为什么把分组写在前端：键的集合由后端保证（写入时会校验"键必须已存在"），
 * 而"怎么分组、叫什么名字、什么控件"是纯展示问题，放前端改起来不用重发布后端。
 *
 * type 取值：
 *   switch  0/1 开关；number 数字；text 单行；textarea 多行（自由文本）；
 *   multi  字符串数组（胶囊多选，options 限定取值）；
 *   kv     对象（键值行编辑）；list 数组里放标量（逐行编辑）；
 *   secret  敏感值，输入框遮罩，后端不回显真值。
 *
 * 为什么新增这几类：设置里原本有多处要手写 JSON（登录方式 `["device","password"]`、
 * 播放器配置 `{}`、用户等级 `[]`），运营看不懂、改错一个引号整站就起不来。
 * 落库仍是原来的 JSON 字符串，后端零改动。
 */
export type FieldType =
  | 'switch'
  | 'number'
  | 'text'
  | 'textarea'
  | 'secret'
  | 'multi'
  | 'kv'
  | 'list'
  | 'select'
  | 'image';

export type FieldOption = { value: string; label: string };

export type SettingField = {
  key: string;
  label: string;
  type?: FieldType;
  hint?: string;
  /** type=multi 的可选值：不填就没有胶囊，只能当普通文本改 */
  options?: FieldOption[];
  /** 卡片内的小标题：同一 section 的字段渲染在一起（广告的分位置就靠它） */
  section?: string;
};

export type SettingGroup = {
  title: string;
  fields: SettingField[];
};

const SWITCH = 'switch' as const;

export const SETTING_GROUPS: SettingGroup[] = [
  {
    /*
     * 站点信息：这些是苹果 CMS 时代 Web 站（C 端网页）的字段，
     * App 一个都不读（客户端标题/logo 都在 App 包内）。
     * 现在 Web 站还没做，字段先保留并把归属写清楚，
     * 免得把「站点名称」当成 App 名字去改。
     */
    title: '站点信息（Web）',
    fields: [
      { key: 'site_name', label: '站点名称', hint: 'Web 站标题；App 不读' },
      { key: 'site_url', label: '站点地址', hint: 'Web 站域名，带 https:// 且不带尾斜杠' },
      { key: 'site_logo', label: '站点 Logo', type: 'image', hint: 'Web 站头部 logo；App 用自己的启动图' },
      { key: 'site_icp', label: '备案号', hint: 'Web 站页脚' },
      { key: 'site_keywords', label: '关键词', hint: 'Web 站 SEO' },
      { key: 'site_description', label: '站点描述', type: 'textarea', hint: 'Web 站 SEO 描述' },
    ],
  },
  {
    title: '基础',
    fields: [
      { key: 'shortplay_type_id', label: '短剧分类 id', hint: '多个用逗号分隔' },
      { key: 'shortplay_search_type_id', label: '短剧搜索分类 id' },
      { key: 'shortplay_tab_type_ids', label: '短剧顶部 tab 分类 id', hint: '3–6 个，逗号分隔' },
      { key: 'app_theme_ui', label: '皮肤（1-5）', type: 'number' },
      { key: 'ui_home_data', label: '首页列数（2 或 3）', type: 'number' },
      { key: 'app_force_login', label: '强制登录', type: SWITCH },
      { key: 'app_detail_autoplay', label: '进详情页自动播放', type: SWITCH },
    ],
  },
  {
    /*
     * 会员体系：从「开关 → 套餐 → 归组」按运营的操作顺序排。
     *
     * vip_group_id 从「基础」搬到这里：它是「买完会员归到哪个组」，
     * 语义上属于会员体系，放在基础里没人找得到。
     *
     * 套餐价格不在这里配——它在「用户 → 会员组」页，每个会员组一行，
     * 填的是售价（×0.1 元）。这里的两项 JSON 是历史遗留，见各自注释。
     */
    title: '会员体系',
    fields: [
      { key: 'member_enabled', label: '会员体系', type: SWITCH },
      {
        key: 'vip_group_id',
        label: '会员组 id（购买会员后归入此组）',
        type: 'number',
        hint: '填「用户 → 会员组」页的 ID；填 0 会导致核销卡密失败',
      },
    ],
  },
  {
    /*
     * 付费墙与试看是一件事：付费墙一开，未解锁的集才走下面的流程。
     *
     *   解锁前 → 给 trysee_minutes 分钟的试看窗口（0 = 不给看）
     *          · 没开 CDN：下发完整地址，客户端到点自己停（抓包可绕过）
     *          · 开了 CDN：按分钟数签地址，到点 CDN 403（抓不到更长的片子）
     *   试看/拦截后 → 会员、积分兑换、看广告三条出口放行
     *   付费墙关 → 全部免费，下面这些字段一律不生效
     */
    title: '付费墙与试看',
    fields: [
      { key: 'paywall_enabled', label: '付费墙', type: SWITCH, hint: '关掉 = 全部免费，试看与积分都不参与' },
      {
        key: 'trysee_minutes',
        label: '试看分钟数',
        type: 'number',
        hint: '没接 CDN 时只靠客户端到点停播（抓包可绕过）；接了 CDN 才会按这个窗口签短地址',
      },
      {
        key: 'cdn_trysee_minutes',
        label: 'CDN 试看分钟数（兜底）',
        type: 'number',
        hint: '上面没配时才用这个值；只与"看多久"有关，不改变由谁来执行',
      },
      { key: 'episode_points', label: '单集所需积分', type: 'number' },
      { key: 'sign_points', label: '签到积分', type: 'number' },
      { key: 'watch_points', label: '观看 30 分钟奖励', type: 'number' },
      { key: 'view_seconds_award_step', label: '观看奖励步长（秒）', type: 'number' },
      { key: 'share_points', label: '分享奖励', type: 'number' },
      { key: 'gold_per_yuan', label: '每元兑换金币', type: 'number' },
      { key: 'withdraw_min_yuan', label: '最低提现（元）', type: 'number' },
    ],
  },
  {
    /*
     * CDN 签名。只管"播放地址怎么签"，试看与否由「付费墙与试看」那组决定：
     * 那边定了试看窗口，这边签名时把有效期收窄到窗口长度，CDN 到点 403。
     *
     * 服务端 internal/service/client_extra.go 的 signedCDN()：
     *   tencent: txTime + txSecret=md5(key+path+txTime)
     *   self   : t + sign=md5(key+path+t)
     * 已解锁/免费按 6 小时；试看地址按 N 分钟 + 30s 起播余量。
     * 客户端拉流 403（onAuthExpired）会回来重新取地址。
     */
    title: 'CDN 签名',
    fields: [
      { key: 'cdn_enabled', label: '启用 CDN', type: SWITCH, hint: '关掉则播放地址原样下发，不签名' },
      { key: 'cdn_sign_type', label: '签名模式', hint: 'tencent = 腾讯云；self = 自建 md5' },
      { key: 'cdn_domain', label: 'CDN 域名', hint: '填了就把地址 host 换过去' },
      { key: 'cdn_sign_key', label: '签名密钥', type: 'secret' },
      { key: 'cdn_sign_rev', label: '签名失效序号', type: 'number' },
      { key: 'player_info', label: '播放器配置', type: 'kv', hint: '键值逐行配置' },
    ],
  },
  {
    title: '登录与注册',
    fields: [
      { key: 'login_default', label: '默认登录方式（device/password）' },
      {
        key: 'login_modes',
        label: '登录方式',
        type: 'multi',
        hint: '至少选一项',
        options: [
          { value: 'device', label: '设备一键登录' },
          { value: 'password', label: '账号密码' },
        ],
      },
      {
        key: 'register_modes',
        label: '注册方式',
        type: 'multi',
        hint: '至少选一项',
        options: [
          { value: 'phone', label: '手机号+短信' },
          { value: 'account', label: '账号密码' },
        ],
      },
      { key: 'register_require_sms', label: '注册需短信验证', type: SWITCH },
      { key: 'device_recovery', label: '设备恢复', type: SWITCH },
      { key: 'device_recovery_salt', label: '设备恢复盐', type: 'secret' },
      { key: 'sms_http_url', label: '短信接口地址' },
      { key: 'sms_ttl_seconds', label: '验证码有效期（秒）', type: 'number' },
      { key: 'sms_daily_limit', label: '每日短信上限', type: 'number' },
      { key: 'session_secret', label: '会话密钥', type: 'secret' },
    ],
  },
  {
    title: '分享与文案',
    fields: [
      { key: 'share_url', label: '分享地址' },
      { key: 'pay_tip_msg', label: '支付提示文案', type: 'textarea' },
      { key: 'pay_tip_url', label: '支付提示链接' },
      { key: 'agreement_url', label: '用户协议' },
      { key: 'privacy_url', label: '隐私政策' },
      { key: 'detail_comment', label: '详情页评论入口', type: SWITCH },
      { key: 'detail_recommend', label: '详情页相关推荐', type: SWITCH },
      { key: 'detail_score', label: '详情页评分', type: SWITCH },
      { key: 'search_hot', label: '热搜词', type: 'textarea', hint: 'JSON 数组' },
    ],
  },
  {
    /*
     * 广告：全部放在一张卡片里，用 section 在卡片内分段
     * （投放设置 / 开屏 / 信息流 / 暂停贴片 / 激励视频 / 横幅），
     * 拆成七个卡片会把一页拉得很长，也不好对照。
     */
    title: '广告',
    fields: [
      { key: 'ad_enabled', label: '广告总开关', type: 'switch', section: '投放设置' },
      {
        key: 'ad_platform',
        label: '广告平台',
        type: 'select',
        section: '投放设置',
        options: [
          { value: 'noop', label: 'noop（自建素材，不接 SDK）' },
          { value: 'tradplus', label: 'TradPlus' },
        ],
      },
      { key: 'ad_consent_text', label: '广告同意文案', type: 'textarea', section: '投放设置', hint: '首启隐私弹窗正文；留空用客户端内置默认文案' },
      { key: 'ad_ssv_secret', label: 'SSV 回调密钥', type: 'secret', section: '投放设置' },
      { key: 'ad_sdk_appid', label: '广告 SDK AppID', section: '投放设置' },

      { key: 'ad_slot_splash', label: '广告位 id', section: '开屏' },
      { key: 'ad_splash_image', label: '开屏图', type: 'image', section: '开屏' },
      { key: 'ad_splash_title', label: '标题', section: '开屏' },
      { key: 'ad_splash_url', label: '跳转地址', section: '开屏' },
      { key: 'ad_splash_seconds', label: '展示秒数', type: 'number', section: '开屏' },

      { key: 'ad_slot_feed', label: '广告位 id', section: '信息流' },
      { key: 'ad_feed_image', label: '配图', type: 'image', section: '信息流' },
      { key: 'ad_feed_title', label: '标题', section: '信息流' },
      { key: 'ad_feed_subtitle', label: '副标题', section: '信息流' },
      { key: 'ad_feed_url', label: '跳转地址', section: '信息流' },
      { key: 'ad_feed_seconds', label: '展示秒数', type: 'number', section: '信息流' },
      { key: 'ad_feed_interval', label: '插入间隔（条）', type: 'number', section: '信息流' },

      { key: 'ad_slot_pause', label: '广告位 id', section: '暂停贴片' },
      { key: 'ad_pause_image', label: '贴片图', type: 'image', section: '暂停贴片' },
      { key: 'ad_pause_title', label: '标题', section: '暂停贴片' },
      { key: 'ad_pause_url', label: '跳转地址', section: '暂停贴片' },
      { key: 'ad_pause_seconds', label: '最短展示秒数', type: 'number', section: '暂停贴片' },

      { key: 'ad_slot_reward', label: '广告位 id', section: '激励视频' },
      { key: 'ad_reward_video', label: '视频地址', section: '激励视频' },
      { key: 'ad_reward_image', label: '封面图', section: '激励视频' },
      { key: 'ad_reward_image', label: '封面图', type: 'image', section: '激励视频' },
      { key: 'ad_reward_url', label: '跳转地址', section: '激励视频' },
      { key: 'ad_reward_seconds', label: '观看秒数', type: 'number', section: '激励视频' },

      { key: 'ad_slot_banner', label: '广告位 id', section: '横幅' },
      { key: 'ad_banner_image', label: '横幅图', section: '横幅' },
      { key: 'ad_banner_image', label: '横幅图', type: 'image', section: '横幅' },
      { key: 'ad_banner_url', label: '跳转地址', section: '横幅' },
    ],
  },
  {
    title: '广告平台（TradPlus）',
    fields: [
      { key: 'tradplus_app_id', label: 'App ID' },
      { key: 'tradplus_splash', label: '开屏位 id' },
      { key: 'tradplus_feed', label: '信息流位 id' },
      { key: 'tradplus_pause', label: '暂停位 id' },
      { key: 'tradplus_banner', label: '横幅位 id' },
      { key: 'tradplus_reward', label: '激励位 id' },
    ],
  },
  {
    title: '采集',
    fields: [
      /*
       * 采集节奏不在这里配：它属于「定时任务」页的一条 cron 记录，
       * Params 留空 = 采全部已发布源，填 id 列表 = 只采这几个。
       * 之前这里有个「采集间隔（分钟）」，但没有任何代码读它，
       * 留着一个填了不起作用的输入框比不提供更糟。
       */
      { key: 'collect_user_agent', label: '采集 UA（留空用浏览器 UA）' },
      { key: 'collect_timeout_seconds', label: '单次超时（秒）', type: 'number' },
      { key: 'collect_concurrency', label: '并发数（1–8）', type: 'number' },
    ],
  },
  {
    title: '支付',
    fields: [
      { key: 'pay_enabled', label: '启用支付', type: SWITCH },
      { key: 'pay_notify_base', label: '回调基地址', hint: '支付平台回调到这里的 /icciu_api.php/v1.Payment/notify' },
      { key: 'pay_order_ttl_minutes', label: '订单有效期（分钟）', type: 'number' },
    ],
  },
];
