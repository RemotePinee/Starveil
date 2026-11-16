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
      { key: 'api_url', label: '资源站根地址（不带 /api.php）' },
      { key: 'cjflag', label: '采集站标识（绑定键前缀，可留空）' },
      { key: 'api_type', label: '类型（1 json）', type: 'number' },
      { key: 'api_mid', label: '模式（1 仅列表 / 2 含播放地址）', type: 'number' },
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
  groups: {
    title: '会员组',
    endpoint: 'groups',
    idKey: 'id',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'name', label: '名称' },
      { key: 'points_daily', label: '日赠' },
      { key: 'points_week', label: '周赠' },
      { key: 'points_month', label: '月赠' },
      { key: 'status', label: '状态' },
    ],
    fields: [
      { key: 'name', label: '名称' },
      { key: 'status', label: '状态', type: 'select', options: [
        { value: 'published', label: '启用' },
        { value: 'draft', label: '停用' },
      ] },
      { key: 'sort', label: '排序', type: 'number' },
      { key: 'points_daily', label: '每日赠送积分', type: 'number' },
      { key: 'points_week', label: '每周赠送积分', type: 'number' },
      { key: 'points_month', label: '每月赠送积分', type: 'number' },
      { key: 'points_year', label: '每年赠送积分', type: 'number' },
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
