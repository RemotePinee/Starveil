/**
 * 设置页字段表：与 migrations/0007_settings_seed.sql 的键一一对应。
 *
 * 为什么把分组写在前端：键的集合由后端保证（写入时会校验"键必须已存在"），
 * 而"怎么分组、叫什么名字、什么控件"是纯展示问题，放前端改起来不用重发布后端。
 *
 * type 取值：
 *   switch  0/1 开关；number 数字；text 单行；textarea 多行（自由文本）；
 *   multi  字符串数组（胶囊多选，options 限定取值）；
 *   player 播放器参数（player_info 的六个键，带标签与说明）；
 *   list   数组里放标量（逐行编辑）；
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
  | 'player'
  | 'list'
  | 'select'
  | 'image';

export type FieldOption = { value: string; label: string };

export type SettingField = {
  key: string;
  label: string;
  type?: FieldType;
  hint?: string;
  placeholder?: string;
  /** type=textarea 的行数；协议全文这类长文本要更大的编辑区 */
  rows?: number;
  /** type=multi 的可选值：不填就没有胶囊，只能当普通文本改 */
  options?: FieldOption[];
  /** 卡片内的小标题：同一 section 的字段渲染在一起（广告的分位置就靠它） */
  section?: string;
};

export type SettingGroup = {
  title: string;
  /** 分组级说明：写清生效端与跨端语义，字段 hint 只讲单个键。 */
  note?: string;
  fields: SettingField[];
};

const SWITCH = 'switch' as const;

export const SETTING_GROUPS: SettingGroup[] = [
  {
    /*
     * 站点信息：Web 端的标题、Logo、备案与 SEO 都从这里读。
     * App 的标题/logo 仍在 App 包内，不读这一组。
     */
    title: '站点信息（Web）',
    note: '只影响 C 端 Web；App 不读这一组。',
    fields: [
      { key: 'site_name', label: '站点名称', section: '站点基础', hint: 'Web 标题、页脚与页面标题；App 不读' },
      { key: 'site_url', label: '站点地址', section: '站点基础', hint: '只给 Go 的 canonical / robots / sitemap 使用，不显示在页面' },
      { key: 'site_logo', label: '站点 Logo', type: 'image', section: '站点基础', hint: '替换 Web 页头和登录页的整个 Logo；App 用自己的启动图' },
      { key: 'site_icp', label: '备案号', section: '站点基础', hint: 'Web 页脚' },
      { key: 'site_keywords', label: '关键词', section: '站点基础', hint: 'Web 页面的 meta keywords' },
      { key: 'site_description', label: '站点描述', type: 'textarea', section: '站点基础', hint: 'Web 页面的 meta description' },
      {
        key: 'app_download_android_url',
        label: 'Android 下载链接（可选覆盖）',
        section: 'App 下载（Web 扫码）',
        placeholder: '留空则同步「系统 → 版本下发」最新地址',
        hint: '留空时 Web 顶栏二维码自动使用「系统 → 版本下发」最新已发布 Android 下载地址；仅当 Web 扫码需指向独立落地页或外部地址时填写（需 https:// 或 http:// 开头）。iOS 在 Web 端固定显示「计划中」',
      },
    ],
  },
  {
    title: '基础',
    note: '短剧分类与皮肤 App/Web 共用；app_*、ui_* 只作用 App。',
    fields: [
      { key: 'shortplay_type_id', label: '短剧分类 id', hint: '多个用逗号分隔' },
      {
        key: 'filter_type_id',
        label: '过滤分类 id',
        // 语义是「从片库视图里藏起来」，不是「预告专用」；多个用逗号分隔。
        // 运营第一次看到这个字段时，唯一能理解它的方式是一个具体场景，所以 hint 带例子。
        hint: '这些分类本身和它下面的片子都会从片库隐藏：分类列表、筛选、搜索里都看不到（仍可按分类 id 直接取）。多个用逗号分隔。例：填预告分类 id，片库里既没有这个分类、也搜不到预告片，首页「新片预告」模块照常显示',
      },
      { key: 'shortplay_search_type_id', label: '短剧搜索分类 id' },
      { key: 'shortplay_tab_type_ids', label: '短剧顶部 tab 分类 id', hint: '3–6 个，逗号分隔' },
      { key: 'app_theme_ui', label: '皮肤（1-5）', type: 'number' },
      { key: 'ui_home_data', label: '首页列数（2 或 3）', type: 'number', hint: '仅 App；Web 使用响应式栅格' },
      { key: 'app_force_login', label: '强制登录', type: SWITCH, hint: '仅 App；Web 只在账户页要求登录' },
      {
        key: 'app_detail_autoplay',
        label: '进播放页自动播放',
        type: SWITCH,
        hint: 'App 内嵌详情页与 Web 播放页共用；关闭后进入先展示待播状态，点击播放再起播',
      },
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
    note: '关闭后 App/Web 停止新购与积分兑换；已开通的会员权益保留。',
    fields: [
      { key: 'member_enabled', label: '会员体系', type: SWITCH, hint: '关闭后 App/Web 不再出现购买入口，播放页隐藏会员解锁' },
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
    note: 'App 与 Web 共用；Web 播放页的锁、试看和积分解锁读同一组值。',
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
    note: 'App/Web 播放地址共用服务端签名；Web 拉流同样受有效期约束。',
    fields: [
      { key: 'cdn_enabled', label: '启用 CDN', type: SWITCH, hint: '关掉则播放地址原样下发，不签名' },
      { key: 'cdn_sign_type', label: '签名模式', hint: 'tencent = 腾讯云；self = 自建 md5' },
      { key: 'cdn_domain', label: 'CDN 域名', hint: '填了就把地址 host 换过去' },
      { key: 'cdn_sign_key', label: '签名密钥', type: 'secret' },
      { key: 'cdn_sign_rev', label: '签名失效序号', type: 'number' },
    ],
  },
  {
    /*
     * 播放与解析：全局的 player_info，和 CDN 签名无关。
     * 它回答的是"片源怎么播"：要不要解析、哪些地址直链、要不要带请求头、红果要不要解密。
     * 每条线路自己的解析方式在「内容 → 播放器」里配，这里只放全局兜底参数。
     */
    title: '播放与解析',
    note: '全局参数 App/Web 共用；单条线路的解析方式在「内容 → 播放器」维护。',
    fields: [
      { key: 'player_info', label: '播放器参数', type: 'player' },
    ],
  },
  {
    title: '登录与注册',
    note: 'Web 的 device 映射为扫码；register_modes 同时约束 Web 与服务端注册接口；device_recovery 仅 App。',
    fields: [
      { key: 'login_default', label: '默认登录方式（device/password）', hint: 'Web 的 device 对应扫码登录' },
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
      { key: 'device_recovery', label: '设备恢复', type: SWITCH },
      { key: 'sms_http_url', label: '短信接口地址' },
      { key: 'sms_ttl_seconds', label: '验证码有效期（秒）', type: 'number' },
      { key: 'sms_daily_limit', label: '每日短信上限', type: 'number' },
    ],
  },
  {
    title: '分享与文案',
    note: '协议、隐私、热搜与详情页三开关 Web 也读；支付提示与分享地址 App/Web 共用。',
    fields: [
      { key: 'share_url', label: '分享地址' },
      { key: 'pay_tip_msg', label: '支付提示文案', type: 'textarea', rows: 3 },
      { key: 'pay_tip_url', label: '支付提示链接', hint: 'Web 会员中心显示为可点击链接' },
      {
        key: 'agreement_url',
        label: '用户协议链接',
        hint: 'App / 外部跳转地址；Web 页脚优先打开它',
      },
      {
        key: 'privacy_url',
        label: '隐私政策链接',
        hint: 'App / 外部跳转地址；Web 页脚优先打开它',
      },
      {
        key: 'agreement_content',
        label: '用户协议正文（Web）',
        type: 'textarea',
        rows: 8,
        hint: 'Web 站内协议页显示；App 只读上面的链接',
      },
      {
        key: 'privacy_content',
        label: '隐私政策正文（Web）',
        type: 'textarea',
        rows: 8,
        hint: 'Web 站内协议页显示；App 只读上面的链接',
      },
      { key: 'detail_comment', label: '详情页评论入口', type: SWITCH, hint: 'App 详情页与 Web 播放页共用' },
      { key: 'detail_recommend', label: '详情页相关推荐', type: SWITCH, hint: 'App 详情页与 Web 详情/播放页共用' },
      { key: 'detail_score', label: '详情页评分', type: SWITCH, hint: 'App 详情页与 Web 详情/播放页共用' },
      { key: 'search_hot', label: '热搜词', type: 'textarea', hint: 'JSON 数组；Web 顶栏搜索展示' },
    ],
  },
  {
    /*
     * 广告：全部放在一张卡片里，用 section 在卡片内分段
     * （投放设置 / 开屏 / 信息流 / 暂停贴片 / 激励视频 / 横幅），
     * 拆成七个卡片会把一页拉得很长，也不好对照。
     */
    title: '广告（App + Web）',
    note: 'App 用广告位 id 与平台 SDK；Web 只用图片/标题/跳转/秒数直投，激励视频由服务端会话校验进度。',
    fields: [
      { key: 'ad_enabled', label: '广告总开关', type: 'switch', section: '投放设置', hint: '关闭后 App 与 Web 的所有广告位都不展示' },
      {
        key: 'ad_platform',
        label: '广告平台',
        type: 'select',
        section: '投放设置',
        options: [
          { value: 'noop', label: 'noop（自建素材，不接 SDK）' },
          { value: 'tradplus', label: 'TradPlus（仅 App）' },
        ],
      },
      { key: 'ad_consent_text', label: '广告同意文案', type: 'textarea', section: '投放设置', hint: '仅 App 首启隐私弹窗；Web 不展示' },
      { key: 'ad_ssv_secret', label: 'SSV 回调密钥', type: 'secret', section: '投放设置', hint: '仅 App 激励视频服务端回调使用' },

      { key: 'ad_slot_splash', label: '广告位 id', section: '开屏', hint: 'Web 用下面的素材渲染开屏，位 id 只用于 App 广告平台' },
      { key: 'ad_splash_image', label: '开屏图', type: 'image', section: '开屏' },
      { key: 'ad_splash_title', label: '标题', section: '开屏' },
      { key: 'ad_splash_url', label: '跳转地址', section: '开屏' },
      { key: 'ad_splash_seconds', label: '展示秒数', type: 'number', section: '开屏', hint: 'Web 关闭按钮的倒计时；0 按 3 秒处理' },

      { key: 'ad_slot_feed', label: '广告位 id', section: '信息流', hint: 'Web 插入首页内容流；位 id 只用于 App 广告平台' },
      { key: 'ad_feed_image', label: '配图', type: 'image', section: '信息流' },
      { key: 'ad_feed_title', label: '标题', section: '信息流' },
      { key: 'ad_feed_subtitle', label: '副标题', section: '信息流' },
      { key: 'ad_feed_url', label: '跳转地址', section: '信息流' },
      { key: 'ad_feed_seconds', label: '展示秒数', type: 'number', section: '信息流', hint: '仅 App；Web 信息流卡片常驻，不按秒消失' },
      { key: 'ad_feed_interval', label: '插入间隔（条）', type: 'number', section: '信息流', hint: '每 N 条内容插一条；0 = Web 不插入' },

      { key: 'ad_slot_pause', label: '广告位 id', section: '暂停贴片', hint: 'Web 在播放器暂停时展示；位 id 只用于 App' },
      { key: 'ad_pause_image', label: '贴片图', type: 'image', section: '暂停贴片' },
      { key: 'ad_pause_title', label: '标题', section: '暂停贴片' },
      { key: 'ad_pause_url', label: '跳转地址', section: '暂停贴片' },
      { key: 'ad_pause_seconds', label: '最短展示秒数', type: 'number', section: '暂停贴片', hint: 'Web 关闭按钮的倒计时；0 按 3 秒处理' },

      { key: 'ad_slot_reward', label: '广告位 id', section: '激励视频', hint: 'Web 用视频/封面图走激励解锁；位 id 只用于 App' },
      { key: 'ad_reward_video', label: '视频地址', section: '激励视频', hint: 'Web 优先播放该视频；留空时用封面图倒计时' },
      { key: 'ad_reward_image', label: '封面图', type: 'image', section: '激励视频' },
      { key: 'ad_reward_title', label: '标题', section: '激励视频' },
      { key: 'ad_reward_url', label: '跳转地址', section: '激励视频' },
      { key: 'ad_reward_seconds', label: '观看秒数', type: 'number', section: '激励视频', hint: '服务端按此校验；Web 也按它倒计时' },

      { key: 'ad_slot_banner', label: '广告位 id', section: '横幅', hint: 'Web 展示在页脚上方；位 id 只用于 App' },
      { key: 'ad_banner_image', label: '横幅图', type: 'image', section: '横幅' },
      { key: 'ad_banner_title', label: '标题', section: '横幅' },
      { key: 'ad_banner_url', label: '跳转地址', section: '横幅' },
    ],
  },
  {
    title: '广告平台（TradPlus，仅 App）',
    note: '仅 App 聚合 SDK；Web 不加载 TradPlus。',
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
    note: '后台采集任务专用，不影响 App/Web 前台展示。',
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
    /*
     * AI 助手：额度三档（guest/user/member）全部后台可改，不写死。
     * 模型只做意图解析，回答由服务端模板拼；rerank 默认关。
     * 密钥（base_url/model/api_key）不在设置页，只走 .env。
     */
    title: 'AI 助手',
    note: '额度按用户消息计，超限降级为关键词搜索不报错；后台助手不限次但单独计成本。',
    fields: [
      {
        key: 'assistant.quota.guest.ip_daily',
        label: '未登录 · 每 IP 每日次数',
        type: 'number',
        section: 'C 端额度',
        hint: '未登录按单轮关键词搜索；耗尽后提示',
      },
      {
        key: 'assistant.quota.user.account_daily',
        label: '登录非会员 · 每账号每日次数',
        type: 'number',
        section: 'C 端额度',
        hint: '与 IP 额度取更严',
      },
      {
        key: 'assistant.quota.user.ip_daily',
        label: '登录非会员 · 每 IP 每日次数',
        type: 'number',
        section: 'C 端额度',
        hint: '与账号额度取更严',
      },
      {
        key: 'assistant.quota.member.account_daily',
        label: '会员 · 每账号每日次数',
        type: 'number',
        section: 'C 端额度',
        hint: '默认继承登录非会员，可单独调高',
      },
      {
        key: 'assistant.quota.member.ip_daily',
        label: '会员 · 每 IP 每日次数',
        type: 'number',
        section: 'C 端额度',
        hint: '与账号额度取更严',
      },
      {
        key: 'assistant.quota.window_hours',
        label: '额度窗口（小时）',
        type: 'number',
        section: 'C 端额度',
        hint: '默认 24；滑动窗口，不用固定窗口',
      },
      {
        key: 'assistant.session.turns',
        label: '单会话保留轮数',
        type: 'number',
        section: '会话与超时',
        hint: '默认 20 轮，超出丢最旧',
      },
      {
        key: 'assistant.response_timeout_ms',
        label: '单次响应超时（毫秒）',
        type: 'number',
        section: '会话与超时',
        hint: '默认 15000；超时降级关键词搜索',
      },
      {
        key: 'assistant.rerank.enabled',
        label: '相似推荐重排',
        type: SWITCH,
        section: '相似推荐',
        hint: '默认关；开启后模型只对候选 ≤N 条打分排序，不生成结果集',
      },
      {
        key: 'assistant.rerank.max_candidates',
        label: '重排候选上限',
        type: 'number',
        section: '相似推荐',
        hint: '默认 8；只给片名+分类+简介前 80 字',
      },
      {
        key: 'assistant.admin.model_enabled',
        label: '后台助手调用模型',
        type: SWITCH,
        section: '后台',
        hint: '关掉退化为本地检索；不限次数，单独计成本',
      },
    ],
  },
  /*
   * 支付这一组曾经有 `pay_enabled` / `pay_order_ttl_minutes` / `pay_notify_base` 三项，
   * 但前两项没有任何服务端代码读它们（改了不起作用，比不提供更糟），
   * 回调地址则挪到了「支付」页底部——那里能直接看到拼好的完整回调地址和来源。
   * 渠道本身在「支付」页维护，设置页不再保留空的支付分组。
   */
];
