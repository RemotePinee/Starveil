/**
 * 会员与播放器相关的资源配置。
 *
 * 单独成文件的原因：schema.ts 已贴到 450 行硬上限，而这三张表语义相近、
 * 各自都不长，放一起最自然。
 *
 * 三者是两条独立链路，别混：
 *   会员组 + 会员套餐 —— 卖身份（买完进哪个组、多少钱、多久）
 *   播放器           —— 决定某条线路怎么播（直链还是走解析）
 */
import type { ResourceConfig } from './types';

/*
 * 会员组 = 身份 + 权限，不承载价格。
 *
 * 拆开的原因：旧模型把「组」和「套餐价」塞在同一张表，导致
 *   1. 想给同一个组配两档价格（月卡/季卡）做不到；
 *   2. 字段标签「每日赠送积分」和实际用途（售价）完全反着，运营必填错。
 *
 * 现在：
 *   会员组（本页）    —— 建组、定权限、指定注册默认组
 *   会员套餐（/plans）—— 卖什么、多少钱、买完进哪个组
 */
export const groupsResource: ResourceConfig = {
  title: '会员组',
  endpoint: 'groups',
  idKey: 'id',
  columns: [
    { key: 'id', label: 'ID' },
    { key: 'name', label: '名称' },
    { key: 'is_default', label: '注册默认' },
    { key: 'status', label: '状态' },
    { key: 'sort', label: '排序' },
  ],
  fields: [
    {
      key: 'name',
      label: '组名称',
      hint: '客户端会员等级显示为「组名 · Lv.组ID」，例如「黄金会员」',
    },
    { key: 'status', label: '状态', type: 'select', options: [
      { value: 'published', label: '启用' },
      { value: 'draft', label: '停用' },
    ] },
    { key: 'sort', label: '排序', type: 'number' },
    /*
     * 注册默认组：用开关而不是下拉，因为后端收的是 bool。
     *
     * 全局唯一由服务端保证：置真时同一事务里把其它组清零，
     * 所以在这里打开它，原来那个组的标记会自动消失。
     */
    {
      key: 'is_default',
      label: '注册后默认归入',
      type: 'switch',
      // 后端 GroupAdminRow.IsDefault 是 bool：提交 1/0 会 400
      switchAs: 'bool',
      hint: '打开后新用户自动进这个组；全局只有一个，打开它会把原来那个关掉。'
        + '它是注册入口，所以只要还是默认组就不允许删除。',
    },
    /*
     * 权限区块：这里以后会持续增加（高清、超前点播、下载…）。
     *
     * 加新权限只有两步：
     *   1. 后端 account.AllPopedoms() 加一项 + GroupAdminRow 加对应布尔字段；
     *   2. 这里插一行，section 保持 '会员权益'。
     * 渲染层按 section 自动并组，不用改任何页面代码。
     *
     * 每一项都必须对应客户端**已经实现且入口处有判定**的功能，
     * 否则就是"勾了也没反应"。
     */
    {
      key: 'ad_free',
      label: '免广告',
      type: 'switch',
      // 同 is_default：权限位在 Go 侧是 bool
      switchAs: 'bool',
      section: '会员权益',
      hint: '开屏、暂停、信息流广告全部跳过；客户端 AdGateway 直接读它',
    },
  ],
};

/*
 * 播放器配置：对齐苹果CMS 的 vodplayer。
 *
 * code 是线路标识（vod_play_from 的标签，也是 vod_episode.source_name），
 * show_name 是客户端线路 tab 上显示的名字，need_parse 决定这条线路是直链播放
 * 还是要拼 parse_url 走解析。
 */
export const playersResource: ResourceConfig = {
  title: '播放器',
  endpoint: 'players',
  idKey: 'id',
  // 后端已支持 page/limit/wd；播放器只有几十条，分页是为了与其它资源页交互一致
  paged: true,
  search: true,
  /*
   * 列表只给"这条线路怎么播"，不摆两列长 URL：
   * URL 在表单里编辑，列表里看两串被截断的地址既占宽又看不出重点。
   */
  columns: [
    { key: 'code', label: '编码', width: 'w-32' },
    { key: 'show_name', label: '名称' },
    { key: 'parse_kind', label: '解析方式', width: 'w-32', render: (row) => parseKindBadge(row) },
    { key: 'status', label: '状态', width: 'w-24' },
  ],
  /*
   * 字段顺序与苹果CMS 后台逐项对应，方便习惯 CMS 的运营直接上手：
   *   基本设置（状态/编码/目标窗口/解析状态/接口地址/排序/名称/备注）
   *   Web 播放器代码（文件/代码）——App 不读，Web 端渲染用
   */
  fields: [
    { key: 'status', label: '状态', type: 'select', options: [
      { value: 'published', label: '启用' },
      { value: 'offline', label: '禁用' },
    ] },
    {
      key: 'code',
      label: '编码',
      hint: '对应采集源 vod_play_from 的标签（如 videojs、hema、youku）；'
        + '这是线路与播放器之间唯一的连接键，改动后已入库的剧集会匹配不到',
    },
    { key: 'target', label: '目标窗口', type: 'select', section: '基本设置', options: [
      { value: '_self', label: '当前' },
      { value: '_blank', label: '新窗口' },
    ], hint: 'Web 端渲染 iframe 时用；App 不读' },
    { key: 'need_parse', label: '解析状态', type: 'switch', section: '基本设置',
      hint: '打开后播放地址前拼「接口地址」；关掉表示直链直接播' },
    {
      key: 'parse_url',
      label: '网页型解析接口',
      section: '基本设置',
      hint: '填"接口前缀"，播放地址会拼在后面，例如 https://jx.example.com/?url= 。'
        + 'Web 端直接 iframe 这个页面；App 端用受限 WebView 嗅探它实际请求的媒体地址',
    },
    {
      key: 'parse_json_url',
      label: 'JSON 解析接口',
      section: '基本设置',
      hint: '返回 {"url": "..."} 的接口前缀，同样只填到 ?url= 。'
        + 'App 优先用它（快、能拿音轨与官方弹幕）；Web 端不支持，会提示用 App。'
        + '两个都填时：App 走 JSON、Web 走网页型',
    },
    { key: 'sort', label: '排序', type: 'number', section: '基本设置', hint: '数值大的排前面' },
    {
      key: 'show_name',
      label: '名称',
      section: '基本设置',
      hint: '客户端线路 tab 上显示的名字（如「河马短剧」）；留空时回落显示编码',
    },
    { key: 'des', label: '备注', section: '基本设置', hint: '播放器简介，如 videojs.com' },
    { key: 'tip', label: '提示', section: '基本设置', hint: '线路下方的说明，可留空' },
    /*
     * Web 播放器代码：苹果CMS 这两块是给网页播放页用的。
     * App 端由 Media3 渲染，完全不读；但要做 Web 端就必须有。
     */
    {
      key: 'code_file',
      label: '播放器文件',
      section: 'Web 播放器代码',
      hint: 'Web 播放页要加载的脚本路径，如 /static/player/videojs.js；App 不读',
    },
    {
      key: 'code_js',
      label: '播放器代码',
      type: 'textarea',
      section: 'Web 播放器代码',
      hint: "把播放地址塞进播放器实例的模板，如 MacPlayer.Html = '<iframe src=…></iframe>'; App 不读",
    },
  ],
};

/*
 * 会员套餐：一组可以有多档价格。
 *
 * 与「会员组」是两张表、两个页面，语义不重叠：
 *   会员组    —— 买完变成什么身份（组 + 权限）
 *   会员套餐  —— 卖什么、多少钱、有效期多久、买完进哪个组
 *
 * 价格单位是「元」，支持两位小数（DECIMAL(10,2)）：填 29.9 就是 29.90 元。
 * 旧模型里价格是「角」（group_points_* ×0.1 元），迁移时已 ×10 换算。
 */
export const plansResource: ResourceConfig = {
  title: '会员套餐',
  endpoint: 'plans',
  idKey: 'id',
  columns: [
    { key: 'id', label: 'ID' },
    { key: 'title', label: '套餐名' },
    { key: 'period', label: '周期' },
    { key: 'days', label: '天数' },
    { key: 'price_yuan', label: '售价（元）' },
    { key: 'status', label: '状态' },
  ],
  fields: [
    { key: 'title', label: '套餐名', hint: '客户端展示用；留空按周期自动生成（如「月卡」）' },
    {
      key: 'group_id',
      label: '购买后归入会员组',
      type: 'number',
      hint: '填「用户 → 会员组」页的 ID；买这个套餐的用户会进那个组',
    },
    { key: 'period', label: '周期', type: 'select', options: [
      { value: 'day', label: '日卡' },
      { value: 'week', label: '周卡' },
      { value: 'month', label: '月卡' },
      { value: 'year', label: '年卡' },
    ] },
    { key: 'days', label: '有效天数', type: 'number', hint: '7 = 7 天体验卡；不填按周期默认（1/7/30/365）' },
    { key: 'price_yuan', label: '售价（元）', type: 'number', hint: '支持两位小数，如 29.9；填 0 客户端不显示这一档' },
    { key: 'status', label: '状态', type: 'select', options: [
      { value: 'published', label: '上架' },
      { value: 'offline', label: '下架' },
      { value: 'draft', label: '草稿' },
    ] },
    { key: 'sort', label: '排序', type: 'number' },
  ],
};

/** 播放器行里列表需要的字段（其余字段只在表单里用）。 */
type PlayerRow = {
  need_parse?: number | boolean;
  parse_url?: string;
  parse_json_url?: string;
};

/**
 * 解析方式徽章：直链 / 网页 / JSON / 网页 + JSON。
 *
 * 把"开了解析但没填地址"单独标成缺配置——这种行在客户端会静默落到按 URL 猜，
 * 运营看不出问题，列表里必须显眼。
 */
function parseKindBadge(row: unknown) {
  const p = row as PlayerRow;
  const parse = Number(p.need_parse) === 1;
  const web = (p.parse_url ?? '').trim() !== '';
  const json = (p.parse_json_url ?? '').trim() !== '';
  if (!parse) return <span className="badge">直链</span>;
  if (!web && !json) return <span className="badge badge-warn">缺解析地址</span>;
  const label = web && json ? '网页 + JSON' : web ? '网页' : 'JSON';
  return <span className="badge badge-ok">{label}</span>;
}
