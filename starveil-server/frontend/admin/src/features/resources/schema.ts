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
import { createElement } from 'react';
import { api } from '@/lib/api';
import { groupsResource, plansResource, playersResource } from './schema/member';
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
  if (typeof row.category_id === 'number') {
    return { id, category_id: row.category_id, status };
  }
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
      // ID 列给足宽度：这是我们的自增主键（5 位起），窄列会被 td 的 ellipsis 截成「443…」
      { key: 'id', label: 'ID', width: 'w-24' },
      { key: 'name', label: '片名' },
      { key: 'category', label: '分类' },
      { key: 'episodes', label: '集数' },
      { key: 'hits', label: '播放' },
      {
        key: 'sources_count',
        label: '来源',
        width: 'w-20',
        // >1 时高亮：提醒运营这片有跨源多卡，需要去 collect/merge 看一下
        render: (row) => {
          const n = Number(row.sources_count ?? 0);
          return createElement(
            'span',
            { className: n > 1 ? 'font-semibold text-warn' : 'text-fg3' },
            String(n),
          );
        },
      },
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
      {
        label: '删除',
        path: 'vods/delete',
        // 单条也走批量形状：后端只有一条 {ids} 解析路径，不用为单条再开一套。
        body: (row) => ({ ids: [Number(row.id)] }),
        danger: true,
        confirm:
          '永久删除这部影片？会同时清掉它的剧集、收藏、弹幕、评论与播放记录，数据库里的这一行直接删掉，删完无法恢复。',
      },
    ],
    // 片库的删除是硬删除（清引用 + 删 vod 行），批量入口必须和单条同一套确认文案
    batchDelete: { path: 'vods/delete', noun: '部影片' },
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
      {
        key: 'cover',
        label: '封面',
        type: 'image',
        hint: '专题卡片的图（1.4 横图）。点右侧「选图」可以上传或从图库挑。',
      },
      { key: 'blurb', label: '简介', type: 'textarea' },
      { key: 'sort', label: '排序', type: 'number' },
      STATUS,
      { key: 'vod_ids', label: '影片 id（逗号分隔）' },
    ],
  },
  live: {
    title: '直播',
    hint: '仅 Android 与 Web 端展示；iOS 端暂未实现直播模块。',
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
      {
        key: 'cover',
        label: '封面',
        type: 'image',
        hint: '直播频道卡的封面图。留空时客户端画频道名首字，不占位。',
      },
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
      // 服务端改成按套餐定价后，订单行必须能看出买的是哪一档、买了多少天，
      // 否则退款/对账只能拿金额反推套餐。
      { key: 'plan_id', label: '套餐ID' },
      { key: 'days', label: '购买天数' },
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
        // 后端 SetOrderStatus('paid') 与支付回调走同一条 SettleOrder：会同时发权益。
        // 旧文案写"不会补发权益"与实现相反，运营照着点会以为只是改状态。
        confirm: '确认把这笔订单标记为已支付？会同时给用户补发会员时长。',
      },
      {
        label: '关闭订单',
        path: 'orders/status',
        body: (row) => ({ order_no: row.order_no, status: 'closed' }),
        when: (row) => row.status === 'pending',
        confirm: '确认关闭这笔待支付订单？',
      },
      {
        // 关单后才到账的单：日对账会把它记成 missing_paid，运营在这里人工确认到账并补权益。
        // 与回调走同一条发放路径（按订单的 grant 区间加天数），审计记 admin:force-settle。
        label: '特批补发',
        path: 'orders/force-settle',
        body: (row) => ({ order_no: row.order_no }),
        when: (row) => row.status === 'closed' || row.status === 'failed',
        confirm: '确认这笔钱已经到账？补发会立刻给用户加会员时长，不可撤销。',
      },
    ],
  },
  gbook: gbookResource,
  livegroups: {
    title: '直播分组',
    hint: '仅 Android 与 Web 端展示；iOS 端暂未实现直播模块。',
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
      { key: 'extend_area', label: '筛选词' },
    ],
    fields: [
      { key: 'name', label: '名称' },
      { key: 'parent_id', label: '父级 id（0=顶级）', type: 'number' },
      { key: 'sort', label: '排序', type: 'number' },
      /*
       * 采集分类 id 的输入项已撤掉。
       *
       * 原因是它从来没起过作用：采集写库只查 collect_bind（采集 → 分类绑定页），
       * category.source_type_id 这一列只有分类自身的增删改查会读写。
       * 两处并存只会让人以为在分类页填了就能采，配错了还查不出来。
       * 数据库列保留不动（删列是破坏性迁移，不值当）。
       */
      /*
       * 筛选词：客户端片库筛选页的四行候选（地区 / 年份 / 题材 / 语言）。
       *
       * 这 4 个值是给人看的逗号串，库里存的是 category.extend_filter 的 JSON，
       * 转换由后端完成——前端不碰 JSON，运营也不会因为格式写错存进脏数据。
       * 留空不等于关闭这一行：后端会按库内真实数据（该分类下影片的 region/year 等）
       * 自动生成候选，所以新分类不配也能用。
       */
      { key: 'extend_area', label: '筛选·地区', hint: '片库筛选页「地区」那一行的候选词。填了就用你给的这几个；不填则按库里实际出现过的地区自动生成。', section: '筛选词' },
      { key: 'extend_year', label: '筛选·年份', hint: '片库筛选页「年份」那一行的候选词。填了就按你写的顺序展示；不填则按库里实际的年份倒序。', section: '筛选词' },
      { key: 'extend_class', label: '筛选·题材', hint: '片库筛选页「题材」那一行的候选词，只在选中某个一级分类之后才出现。不填则这一行不显示。', section: '筛选词' },
      { key: 'extend_lang', label: '筛选·语言', hint: '片库筛选页「语言」那一行的候选词。不填则按库里实际出现过的语言自动生成。', section: '筛选词' },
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
  groups: groupsResource,
  players: playersResource,
  plans: plansResource,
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
