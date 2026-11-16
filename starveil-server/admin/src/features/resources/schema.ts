/**
 * 后台各页的资源配置：一份表决定列、表单字段与接口。
 *
 * 加一个新页面 = 在这里加一条；页面组件不需要改。
 */
export type FieldType = 'text' | 'number' | 'select' | 'textarea' | 'switch';

export type Field = {
  key: string;
  label: string;
  type?: FieldType;
  options?: { value: string; label: string }[];
};

export type ResourceConfig = {
  /** 左侧导航标题 */
  title: string;
  /** 后台接口路径（相对 /admin/api/） */
  endpoint: string;
  /** 主键字段名 */
  idKey: string;
  /** 是否只读（订单/用户/提现这类不给新增） */
  readonly?: boolean;
  /** 表格里显示的列 */
  columns: { key: string; label: string }[];
  /** 编辑表单字段 */
  fields: Field[];
  /** 列表是否分页（用 page/limit 参数） */
  paged?: boolean;
  /** 直接下载的 CSV 地址（相对 /admin/api/） */
  exportPath?: string;
  /** 详情接口（GET，带 ?id=），配置后行内出现「详情」 */
  detailPath?: string;
  /**
   * 层级字段名（如 parent_id）。配置后列表按父子顺序排列，
   * 子项缩进并在前面显示 └，父级列显示父级名称而不是 id。
   */
  treeKey?: string;
  /**
   * 行内动作按钮（如订单的「标记已支付」「关闭订单」）。
   *
   * path 是相对 /admin/api/ 的 POST 地址；body 由当前行生成；
   * when 不满足时按钮不出现（例如已支付的订单不再给「标记已支付」）。
   */
  rowActions?: RowAction[];
};

export type RowAction = {
  label: string;
  path: string;
  body: (row: Record<string, unknown>) => Record<string, unknown>;
  when?: (row: Record<string, unknown>) => boolean;
  /** 需要二次确认时的提示文案 */
  confirm?: string;
};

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
      { key: 'updated_at', label: '更新' },
    ],
    fields: [],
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
  'live/groups': {
    title: '直播分组',
    endpoint: 'live/groups',
    idKey: 'id',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'name', label: '名称' },
      { key: 'sort', label: '排序' },
    ],
    fields: [
      { key: 'name', label: '名称' },
      { key: 'sort', label: '排序', type: 'number' },
      STATUS,
    ],
  },
  messages: {
    title: '推送',
    endpoint: 'messages',
    idKey: 'id',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'title', label: '标题' },
      { key: 'kind', label: '类型' },
    ],
    fields: [
      { key: 'title', label: '标题' },
      { key: 'content', label: '内容', type: 'textarea' },
      {
        key: 'kind',
        label: '类型',
        type: 'select',
        options: [
          { value: 'notice', label: '公告' },
          { value: 'push', label: '推送' },
          { value: 'system', label: '系统' },
        ],
      },
      { key: 'link_type', label: '跳转类型（url/vod/topic）' },
      { key: 'link_id', label: '跳转 id', type: 'number' },
      { key: 'link_url', label: '跳转链接' },
    ],
  },
  versions: {
    title: '版本',
    endpoint: 'versions',
    idKey: 'id',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'platform', label: '平台' },
      { key: 'version', label: '版本' },
      { key: 'build', label: 'build' },
      { key: 'gray', label: '灰度' },
    ],
    fields: [
      {
        key: 'platform',
        label: '平台',
        type: 'select',
        options: [
          { value: 'android', label: 'Android' },
          { value: 'ios', label: 'iOS' },
        ],
      },
      { key: 'version', label: '版本号' },
      { key: 'build', label: 'build 号', type: 'number' },
      { key: 'url', label: '下载地址' },
      { key: 'changelog', label: '更新说明', type: 'textarea' },
      { key: 'gray', label: '灰度百分比', type: 'number' },
      { key: 'force', label: '强制更新', type: 'switch' },
      STATUS,
    ],
  },
  orders: {
    title: '订单',
    endpoint: 'orders',
    idKey: 'id',
    readonly: true,
    paged: true,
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
  withdraws: {
    title: '提现',
    endpoint: 'withdraws',
    idKey: 'id',
    readonly: true,
    paged: true,
    exportPath: 'withdraws/export',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'username', label: '用户' },
      { key: 'amount', label: '金额' },
      { key: 'method', label: '方式' },
      { key: 'realname', label: '姓名' },
      { key: 'status', label: '状态' },
    ],
    fields: [],
  },
  gbook: {
    title: '留言审核',
    endpoint: 'gbook',
    idKey: 'id',
    paged: true,
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'user_name', label: '用户' },
      { key: 'content', label: '内容' },
      { key: 'status', label: '状态' },
      { key: 'created_at', label: '时间' },
    ],
    fields: [
      { key: 'status', label: '状态', type: 'select', options: [
        { value: 'published', label: '通过' },
        { value: 'pending', label: '待审' },
        { value: 'rejected', label: '拒绝' },
      ] },
    ],
  },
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
  paychannels: {
    title: '支付渠道',
    endpoint: 'paychannels',
    idKey: 'id',
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'code', label: '标识' },
      { key: 'name', label: '名称' },
      { key: 'provider', label: '驱动' },
      { key: 'sort', label: '排序' },
      { key: 'status', label: '状态' },
    ],
    fields: [
      { key: 'code', label: '标识（如 epay）' },
      { key: 'name', label: '名称' },
      { key: 'provider', label: '驱动（epay）' },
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
  danmaku: {
    title: '弹幕库',
    endpoint: 'danmaku',
    idKey: 'id',
    paged: true,
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'vod_name', label: '影片' },
      { key: 'episode', label: '集' },
      { key: 'at', label: '时间' },
      { key: 'text', label: '内容' },
      { key: 'status', label: '状态' },
    ],
    fields: [
      { key: 'status', label: '状态（1 显示 / 0 屏蔽）', type: 'number' },
    ],
  },
  comments: {
    title: '评论审核',
    endpoint: 'comments',
    idKey: 'id',
    paged: true,
    columns: [
      { key: 'id', label: 'ID' },
      { key: 'vod_name', label: '影片' },
      { key: 'user_name', label: '用户' },
      { key: 'content', label: '内容' },
      { key: 'status', label: '状态' },
      { key: 'created_at', label: '时间' },
    ],
    fields: [
      { key: 'status', label: '状态', type: 'select', options: [
        { value: 'published', label: '通过' },
        { value: 'pending', label: '待审' },
        { value: 'rejected', label: '拒绝' },
      ] },
    ],
  },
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
