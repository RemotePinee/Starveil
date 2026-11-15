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
export type FieldType = 'switch' | 'number' | 'text' | 'textarea' | 'secret' | 'multi' | 'kv' | 'list';

export type FieldOption = { value: string; label: string };

export type SettingField = {
  key: string;
  label: string;
  type?: FieldType;
  hint?: string;
  /** type=multi 的可选值：不填就没有胶囊，只能当普通文本改 */
  options?: FieldOption[];
};

export type SettingGroup = {
  title: string;
  fields: SettingField[];
};

const SWITCH = 'switch' as const;

export const SETTING_GROUPS: SettingGroup[] = [
  {
    title: '站点',
    fields: [
      { key: 'site_name', label: '站点名称' },
      { key: 'site_url', label: '站点地址', hint: '带 https://，不带尾斜杠' },
      { key: 'site_logo', label: '站点 Logo' },
      { key: 'site_icp', label: '备案号' },
      { key: 'site_keywords', label: '关键词' },
      { key: 'site_description', label: '站点描述', type: 'textarea' },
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
      { key: 'vip_group_id', label: '会员组 id', type: 'number' },
      { key: 'app_force_login', label: '强制登录', type: SWITCH },
      { key: 'app_detail_autoplay', label: '进详情页自动播放', type: SWITCH },
    ],
  },
  {
    title: '会员体系',
    fields: [
      { key: 'member_enabled', label: '会员体系', type: SWITCH },
      { key: 'vip_plans', label: '会员套餐', type: 'textarea', hint: 'JSON 数组' },
      { key: 'user_levels', label: '用户等级', type: 'list', hint: '一行一项' },
    ],
  },
  {
    title: '付费墙与积分',
    fields: [
      { key: 'paywall_enabled', label: '付费墙', type: SWITCH },
      { key: 'shortplay_legacy_client_sign', label: '短剧客户端自签（历史兼容）', type: SWITCH, hint: '默认关闭，新部署不要开' },
      { key: 'shortplay_sign_secret', label: '短剧自签密钥', type: 'secret' },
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
    title: 'CDN 与试看',
    fields: [
      { key: 'cdn_enabled', label: '启用 CDN', type: SWITCH },
      { key: 'cdn_sign_type', label: 'CDN 签名模式（tencent/self）' },
      { key: 'cdn_domain', label: 'CDN 域名' },
      { key: 'cdn_sign_key', label: 'CDN 签名密钥', type: 'secret' },
      { key: 'cdn_trysee_minutes', label: 'CDN 试看分钟数', type: 'number' },
      { key: 'cdn_sign_rev', label: 'CDN 签名失效序号', type: 'number', hint: '地址泄露时 +1 立刻失效' },
      { key: 'trysee_status', label: '独立试看开关', type: SWITCH },
      { key: 'trysee_minutes', label: '独立试看分钟数', type: 'number' },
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
    title: '广告',
    fields: [
      { key: 'ad_enabled', label: '广告总开关', type: SWITCH },
      { key: 'ad_platform', label: '广告平台（noop/tradplus）' },
      { key: 'ad_consent_text', label: '广告同意文案', type: 'textarea' },
      { key: 'ad_ssv_secret', label: 'SSV 回调密钥', type: 'secret' },
      { key: 'ad_slot_splash', label: '开屏广告位 id' },
      { key: 'ad_splash_image', label: '开屏图' },
      { key: 'ad_splash_title', label: '开屏标题' },
      { key: 'ad_splash_url', label: '开屏跳转' },
      { key: 'ad_splash_seconds', label: '开屏秒数' },
      { key: 'ad_slot_feed', label: '信息流广告位 id' },
      { key: 'ad_feed_image', label: '信息流图' },
      { key: 'ad_feed_title', label: '信息流标题' },
      { key: 'ad_feed_subtitle', label: '信息流副标题' },
      { key: 'ad_feed_url', label: '信息流跳转' },
      { key: 'ad_feed_seconds', label: '信息流秒数', type: 'number' },
      { key: 'ad_feed_interval', label: '信息流间隔', type: 'number' },
      { key: 'ad_slot_pause', label: '暂停贴片广告位 id' },
      { key: 'ad_pause_image', label: '暂停贴片图' },
      { key: 'ad_pause_title', label: '暂停贴片标题' },
      { key: 'ad_pause_url', label: '暂停贴片跳转' },
      { key: 'ad_pause_seconds', label: '暂停贴片秒数', type: 'number' },
      { key: 'ad_slot_reward', label: '激励视频广告位 id' },
      { key: 'ad_reward_video', label: '激励视频地址' },
      { key: 'ad_reward_image', label: '激励视频封面' },
      { key: 'ad_reward_title', label: '激励视频标题' },
      { key: 'ad_reward_url', label: '激励视频跳转' },
      { key: 'ad_reward_seconds', label: '激励视频秒数', type: 'number' },
      { key: 'ad_slot_banner', label: '横幅广告位 id' },
      { key: 'ad_banner_image', label: '横幅图' },
      { key: 'ad_banner_title', label: '横幅标题' },
      { key: 'ad_banner_url', label: '横幅跳转' },
      { key: 'ad_sdk_appid', label: '广告 SDK AppID' },
      { key: 'ad_startup_html', label: '启动页 HTML', type: 'textarea' },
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
    title: '应用与首页',
    fields: [
      /*
       * 轮播样式：客户端只解析 app_banner_style（StartupDto.bannerStyle →
       * StartupConfig.bannerStyleCode），但首页轮播用的是固定 16:9（BANNER_RATIO），
       * 没有任何一处读这个值——所以现在填 1–5 视觉上没有区别。
       * 这里保留输入框（后端仍会下发），并在文案里写明"暂未生效"，
       * 免得运营改完找不到变化。
       *
       * banner_style 是插件时代的旧键：客户端连解析都没有，两个键不是一回事。
       * 已从界面移除，避免两个"轮播风格"并排放着让人以为要成对设置。
       */
      { key: 'app_banner_style', label: '轮播样式（1-5 · 暂未生效）', type: 'number', hint: '客户端已下发但首页仍用固定 16:9' },
      { key: 'app_ui_tab_fun', label: '底部功能位（第二栏）', type: 'number', hint: '1 = 专题，其它 = 直播' },
      { key: 'app_config_img', label: '配置页图片' },
      { key: 'app_config_url', label: '配置页链接' },
      // 底栏与首页模块已经搬到「首页装修 · 编排」里改，设置页不再重复放一份：
      // 同一份 JSON 两个入口改，很容易互相覆盖。
      { key: 'banner_limit', label: '轮播条数上限', type: 'number', hint: '客户端暂无该字段，仅随 startup 下发' },
      { key: 'allowed_origins', label: '跨域白名单', type: 'textarea', hint: 'JSON 数组' },
    ],
  },
  {
    title: '采集',
    fields: [
      { key: 'collect_user_agent', label: '采集 UA' },
      { key: 'collect_timeout_seconds', label: '单次超时（秒）', type: 'number' },
      { key: 'collect_concurrency', label: '并发数', type: 'number' },
      { key: 'collect_interval_minutes', label: '采集间隔（分钟）', type: 'number' },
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
