/**
 * 后台各页的资源配置：一份表决定列、表单字段与接口。
 *
 * 加一个新页面 = 在这里加一条；页面组件不需要改。
 * 只登记 router 里真的有路由的资源——没有路由的配置等于死配置，
 * 会让人误以为"后台支持这件事"，所以宁可删掉。
 *
 * 类型在 ./schema/types.ts，审核三件套（评论/留言/弹幕）在 ./schema/review.ts：
 * 审核资源的状态取值与后端逐字对齐，单列一处改。
 */
import { api } from '@/lib/api';
import {
  commentsResource,
  danmakuResource,
  gbookResource,
} from './schema/review';
import type { Field, ResourceConfig } from './schema/types';

export type {
  BadgeTone,
  ColumnSpec,
  Field,
  FieldType,
  ResourceConfig,
  ReviewConfig,
  RowAction,
  StatusBadgeMap,
  StatusFilter,
  StatusFilterOption,
} from './schema/types';

const STATUS: Field = {
  key: 'status',
  label: '状态',
  type: 'select',
  options: [
    { value: 'published', label: '已发布' },
    { value: 'draft', label: '草稿' },
    { value: 'offline', label: '已下线' },
  ],
};

/**
 * vodStatusBody 组装 vods/update 的请求体。
 *
 * 该接口是 `UPDATE vod SET category_id=?, status=?`——整列覆盖。
 * 列表行只带分类名，没有 category_id，直接发 0 会把分类清空，
 * 所以先取一次详情把 category_id 带上（片库页只有这一处慢一步，可以接受）。
 */
async function vodStatusBody(row: Record<string, unknown>, status: string) {
  const id = Number(row.id);
  const detail = await api.get<{ category_id?: number }>(`vods/detail?id=${id}`);
  return { id, category_id: Number(detail.category_id ?? 0), status };
}

export const RESOURCES: Record<string, ResourceConfig> = {
  content: {
    title: '片库',
    endpoint: 'vods/list',
    idKey: 'id',
    readonly: true,
    paged: true,
    detailPath: 'vods/detail',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'name', label: '片名' },
      { key: 'category', label: '分类' },
      { key: 'episodes', label: '集数' },
      { key: 'hits', label: '播放' },
      { key: 'status', label: '状态' },
      { key: 'updated_at', label: '更新' },
    ],
    // 片库的编辑只开放"分类/状态"两件事，其余字段由采集维护
    fields: [],
    rowActions: [
      {
        label: '下架',
        path: 'vods/update',
        body: (row) => vodStatusBody(row, 'offline'),
        when: (row) => String(row.status) !== 'offline',
        confirm: '下架后客户端搜不到这部片，已收藏的用户也打不开；确认下架？',
      },
      {
        label: '上架',
        path: 'vods/update',
        body: (row) => vodStatusBody(row, 'published'),
        when: (row) => String(row.status) === 'offline',
        confirm: '确认重新上架？上架后立刻在客户端可见。',
      },
    ],
  },
  topics: {
    title: '专题',
    endpoint: 'topics',
    idKey: 'id',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'title', label: '标题' },
      { key: 'status', label: '状态' },
      { key: 'sort', label: '排序' },
    ],
    fields: [
      { key: 'title', label: '标题' },
      { key: 'subtitle', label: '副标题' },
      { key: 'cover', label: '封面' },
      { key: 'blurb', label: '简介', type: 'textarea' },
      { key: 'sort', label: '排序', type: 'number' },
      STATUS,
      { key: 'vod_ids', label: '影片 id（逗号分隔）' },
    ],
  },
  live: {
    title: '直播',
    endpoint: 'live',
    idKey: 'id',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'name', label: '名称' },
      { key: 'group_id', label: '分组' },
      { key: 'status', label: '状态' },
    ],
    fields: [
      { key: 'name', label: '名称' },
      { key: 'group_id', label: '分组 id', type: 'number' },
      { key: 'cover', label: '封面' },
      { key: 'url', label: '播放地址' },
      { key: 'epg_url', label: '节目单地址' },
      { key: 'sort', label: '排序', type: 'number' },
      STATUS,
    ],
  },
  orders: {
    title: '订单',
    endpoint: 'orders',
    idKey: 'id',
    readonly: true,
    // 后端 Orders(status, page, limit)：支持翻页，但没有关键字参数
    paged: true,
    search: false,
    exportPath: 'orders/export',
    columns: [
      { key: 'order_no', label: '单号' },
      { key: 'username', label: '用户' },
      { key: 'amount', label: '金额' },
      { key: 'payment', label: '渠道' },
      { key: 'status', label: '状态' },
      { key: 'created_at', label: '时间' },
    ],
    fields: [],
    rowActions: [
      {
        label: '标记已支付',
        path: 'orders/status',
        body: (row) => ({ order_no: row.order_no, status: 'paid' }),
        when: (row) => row.status === 'pending',
        confirm: '确认把这笔订单标记为已支付？不会补发权益。',
      },
      {
        label: '关闭订单',
        path: 'orders/status',
        body: (row) => ({ order_no: row.order_no, status: 'closed' }),
        when: (row) => row.status === 'pending',
        confirm: '确认关闭这笔待支付订单？',
      },
    ],
  },
  gbook: gbookResource,
  livegroups: {
    title: '直播分组',
    endpoint: 'live/groups',
    idKey: 'id',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'name', label: '名称' },
      { key: 'sort', label: '排序' },
      { key: 'status', label: '状态' },
    ],
    fields: [
      { key: 'name', label: '名称' },
      { key: 'sort', label: '排序', type: 'number' },
      { key: 'status', label: '状态', type: 'select', options: [
        { value: 'published', label: '启用' },
        { value: 'offline', label: '停用' },
      ] },
    ],
  },
  sources: {
    title: '采集源',
    endpoint: 'collect/sources',
    idKey: 'id',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'name', label: '名称' },
      { key: 'api_url', label: '地址' },
      { key: 'sort', label: '排序' },
      { key: 'status', label: '状态' },
    ],
    fields: [
      { key: 'name', label: '名称' },
      /*
       * 采集地址要和苹果CMS 的 cjurl 一致：**完整地址**，含 api.php/provide/vod/
       * 与 ?key=。后端只往后追加 ac/pg/at，不再拼路径——写"根地址"会把用户的
       * 地址拼成两遍。
       */
      { key: 'api_url', label: '采集地址（完整，如 https://站点/api.php/provide/vod/?key=xxx）' },
      /*
       * 接口类型三态，对齐苹果CMS collect_type：
       * 0 自动（先试 JSON 再试 XML）/ 1 XML / 2 JSON。
       * 默认自动，运营点一次"测试"就会把真实格式写回来。
       */
      /*
       * 选项值是数字：后端 api_type 是 int。
       * 写成字符串会让 Go 的 json.Decode 直接把整个请求判成「不是合法 JSON」。
       */
      { key: 'api_type', label: '接口类型', type: 'select', options: [
        { value: 0, label: '自动检测' },
        { value: 1, label: 'XML' },
        { value: 2, label: 'JSON' },
      ] },
      { key: 'api_mid', label: '资源类型', type: 'select', options: [
        { value: 1, label: '视频' },
      ] },
      { key: 'collect_param', label: '附加参数（原样拼在请求末尾，如 &ct=1）' },
      { key: 'filter_type', label: '数据操作', type: 'select', options: [
        { value: 1, label: '新增 + 更新' },
        { value: 2, label: '仅新增' },
        { value: 3, label: '仅更新' },
      ] },
      { key: 'filter_from', label: '只保留播放器代码（逗号分隔，留空不过滤）' },
      { key: 'sync_pic', label: '同步图片', type: 'select', options: [
        { value: 1, label: '跟随全局' },
        { value: 2, label: '开启' },
        { value: 3, label: '关闭' },
      ] },
      { key: 'sort', label: '排序', type: 'number' },
      { key: 'status', label: '状态', type: 'select', options: [
        { value: 'published', label: '启用' },
        { value: 'offline', label: '停用' },
      ] },
    ],
  },
  categories: {
    title: '分类',
    endpoint: 'categories',
    idKey: 'id',
    treeKey: 'parent_id',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'name', label: '名称' },
      { key: 'parent_id', label: '父级' },
      { key: 'vod_count', label: '影片数' },
      { key: 'sort', label: '排序' },
    ],
    fields: [
      { key: 'name', label: '名称' },
      { key: 'parent_id', label: '父级 id（0=顶级）', type: 'number' },
      { key: 'sort', label: '排序', type: 'number' },
      { key: 'source_type_id', label: '采集分类 id' },
    ],
  },
  /*
   * 会员组 = 身份 + 权限，不再承载价格。
   *
   * 拆开的原因：旧模型把「组」和「套餐价」塞在同一张表，导致
   *   1. 想给同一个组配两档价格（月卡/季卡）做不到；
   *   2. 字段标签「每日赠送积分」和实际用途（售价）完全反着，运营必填错。
   *
   * 现在：
   *   会员组（本页）  —— 建组、定权限、指定注册默认组
   *   会员套餐（/plans）—— 卖什么、多少钱、买完进哪个组
   */
  groups: {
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
        hint: '打开后新用户自动进这个组；全局只有一个，打开它会把原来那个关掉。'
          + '它是注册入口，所以只要还是默认组就不允许删除。',
      },
      /*
       * 权限：一项一个开关，勾上就生效。
       *
       * 这里的每一项都必须对应客户端**已经实现且入口处有判定**的功能，
       * 否则就是"勾了也没反应"。当前只有免广告满足条件（AdGateway 读它）。
       * 高清、超前点播、下载、离线在客户端都没有实现；投屏已实现但决定全员开放。
       */
      /*
       * 权限区块：这里以后会持续增加（高清、超前点播、下载…）。
       *
       * 加新权限只有两步：
       *   1. 后端 account.AllPopedoms() 加一项 + GroupAdminRow 加对应布尔字段；
       *   2. 这里插一行，section 保持 '会员权益'。
       * 渲染层按 section 自动并组，不用改任何页面代码。
       */
      {
        key: 'ad_free',
        label: '免广告',
        type: 'switch',
        section: '会员权益',
        hint: '开屏、暂停、信息流广告全部跳过；客户端 AdGateway 直接读它',
      },
    ],
  },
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
  plans: {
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
  },
  danmaku: danmakuResource,
  comments: commentsResource,
  users: {
    title: '用户',
    endpoint: 'users',
    idKey: 'id',
    paged: true,
    detailPath: 'users/detail',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'username', label: '用户名' },
      { key: 'phone', label: '手机' },
      { key: 'group_id', label: '会员组' },
      { key: 'points', label: '积分' },
      { key: 'status', label: '状态' },
    ],
    fields: [
      { key: 'group_id', label: '会员组 id', type: 'number' },
      {
        key: 'status',
        label: '状态',
        type: 'select',
        options: [
          { value: 'active', label: '正常' },
          { value: 'banned', label: '封禁' },
        ],
      },
    ],
  },
};
