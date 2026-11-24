/**
 * 审核类资源：评论 / 留言 / 弹幕。
 *
 * 单独一个文件，是因为这三个资源的字段几乎一样、状态取值又必须和后端逐字对齐，
 * 挨在一起改才看得出差异；散在 schema.ts 里容易只改一处。
 *
 * 后端契约（服务端同步改，两端以此为准）：
 * - 评论 / 留言 status：pending 待审、published 通过、rejected 拒绝
 * - 弹幕 status：0 待审（屏蔽）、1 正常
 * - 新写入默认：评论待审、留言直接通过、弹幕待审
 * - 审核页默认只列待审，历史行靠表格上方的状态筛选切到「全部」才看得到
 * - 审核接口 POST {comments,gbook,danmaku}/status：
 *   body {ids:[1,2],"status":...} 批量，{id:1,"status":...} 单条，返回 {applied:N}
 */
import type {
  ResourceConfig,
  ReviewConfig,
  RowAction,
  StatusBadgeMap,
  StatusFilter,
  StatusFilterOption,
} from './types';

/**
 * 审核队列每页条数。
 *
 * service 层 reviewPage 把 limit<=0 或 >100 一律重置成 50，所以取 50：
 * 既落在上限内，也正好是后端默认值，翻页时不会出现"请求一页回来两页"。
 */
const REVIEW_PAGE_SIZE = 50;

/** 评论与留言共用的状态映射：待审警示、通过强调、拒绝中性。 */
const POST_BADGE: StatusBadgeMap = {
  pending: { label: '待审', tone: 'warn' },
  published: { label: '已通过', tone: 'ok' },
  rejected: { label: '已拒绝', tone: 'neutral' },
};

/**
 * 弹幕三态：0 待审 / 1 已通过（可见）/ 2 已拒绝。
 *
 * 0 与 2 都不可见，但语义不同：0 是还没审（作者本人仍看得到自己那条），
 * 2 是审完决定不放行（任何人包括作者都看不到）。旧表把两者挤在同一个 0 上，
 * 后台无法回答"这条到底审没审"，对 0 点「屏蔽」更是空操作——三态正是为此拆开的。
 */
const DANMAKU_BADGE: StatusBadgeMap = {
  '0': { label: '待审', tone: 'warn' },
  '1': { label: '已通过', tone: 'ok' },
  '2': { label: '已拒绝', tone: 'neutral' },
};

/** 当前行是否已经是目标状态：弹幕是数字、评论是字符串，统一按字符串比。 */
function isStatus(row: Record<string, unknown>, status: string | number): boolean {
  return String(row.status) === String(status);
}

/**
 * reviewActions 由审核配置生成两个行内动作。
 *
 * - 只在当前状态与目标状态不同时出现：已是「已通过」的行不该再看到「通过」。
 * - 通过侧不要确认（审核队列靠它刷速度），拒绝侧要确认（对外可见、且要说清后果）。
 */
function reviewActions(review: ReviewConfig): RowAction[] {
  return [
    {
      label: review.approve.label,
      path: review.path,
      body: (row) => ({ id: row.id, status: review.approve.status }),
      when: (row) => !isStatus(row, review.approve.status),
    },
    {
      label: review.reject.label,
      path: review.path,
      body: (row) => ({ id: row.id, status: review.reject.status }),
      when: (row) => !isStatus(row, review.reject.status),
      confirm: `确认${review.reject.label}这条${review.noun}？客户端将不再展示。`,
    },
  ];
}

const COMMENTS_REVIEW: ReviewConfig = {
  path: 'comments/status',
  approve: { status: 'published', label: '通过' },
  reject: { status: 'rejected', label: '拒绝' },
  noun: '评论',
};

const GBOOK_REVIEW: ReviewConfig = {
  path: 'gbook/status',
  approve: { status: 'published', label: '通过' },
  reject: { status: 'rejected', label: '拒绝' },
  noun: '留言',
};

const DANMAKU_REVIEW: ReviewConfig = {
  path: 'danmaku/status',
  approve: { status: 1, label: '通过' },
  reject: { status: 2, label: '拒绝' },
  noun: '弹幕',
};


/** 待审档：筛选第一项与默认档指向同一个常量，默认值只写这一遍。 */
const POST_PENDING: StatusFilterOption = { value: 'pending', label: '待审' };

/** 「全部」档：值留空，fetchRows 见到空值就不带 status。 */
const ALL_STATUS: StatusFilterOption = { value: '', label: '全部' };

/** 评论 / 留言共用的状态下拉：值与徽章映射一致，避免一处「通过」一处「已通过」。 */
const POST_STATUS_OPTIONS = [
  POST_PENDING,
  { value: 'published', label: '已通过' },
  { value: 'rejected', label: '已拒绝' },
];

/**
 * 评论 / 留言的状态筛选。
 *
 * 默认档是「待审」：新写入的评论一律待审，进页面就该是待办队列；
 * 「全部」是历史行的唯一入口——已通过的那批、以及误拒要改回的行都在它后面。
 */
const POST_STATUS_FILTER: StatusFilter = {
  key: 'status',
  label: '状态筛选',
  defaultValue: POST_PENDING.value,
  options: [...POST_STATUS_OPTIONS, ALL_STATUS],
};

/** 弹幕是 0 / 1 整数：待审 0（写入默认值）、正常 1；「全部」放行全量。 */
const DANMAKU_PENDING: StatusFilterOption = { value: 0, label: '待审' };

const DANMAKU_STATUS_FILTER: StatusFilter = {
  key: 'status',
  label: '状态筛选',
  defaultValue: DANMAKU_PENDING.value,
  options: [
    DANMAKU_PENDING,
    { value: 1, label: '已通过' },
    { value: 2, label: '已拒绝' },
    ALL_STATUS,
  ],
};

/**
 * defaultFilter 由筛选配置派生。
 *
 * 默认档只写在 filter.defaultValue 一处：这里再写一遍迟早会和控件初值打架
 * ——筛选显示「待审」、请求却带着别的状态。
 */
function defaultFilterOf(filter: StatusFilter): Record<string, string | number> {
  return { [filter.key]: filter.defaultValue };
}

export const commentsResource: ResourceConfig = {
  title: '评论审核',
  endpoint: 'comments',
  idKey: 'id',
  // ListComments 读 status + page/limit 并回 total；没有 wd 参数 → 不画搜索框
  paged: true,
  search: false,
  limit: REVIEW_PAGE_SIZE,
  // 进页面就是待办队列：新写入的评论一律待审
  defaultFilter: defaultFilterOf(POST_STATUS_FILTER),
  filter: POST_STATUS_FILTER,
  columns: [
    { key: 'id', label: 'ID' },
    { key: 'vod_name', label: '影片' },
    { key: 'user_name', label: '用户' },
    { key: 'content', label: '内容' },
    { key: 'status', label: '状态', badge: POST_BADGE },
    { key: 'created_at', label: '时间' },
  ],
  fields: [{ key: 'status', label: '状态', type: 'select', options: POST_STATUS_OPTIONS }],
  rowActions: reviewActions(COMMENTS_REVIEW),
  review: COMMENTS_REVIEW,
};

export const gbookResource: ResourceConfig = {
  title: '留言审核',
  endpoint: 'gbook',
  idKey: 'id',
  // ListGbook 读 status + page/limit 并回 total；没有 wd 参数 → 不画搜索框
  paged: true,
  search: false,
  limit: REVIEW_PAGE_SIZE,
  // 留言新写入直接通过，待审队列通常是人工改回待审的那批
  defaultFilter: defaultFilterOf(POST_STATUS_FILTER),
  filter: POST_STATUS_FILTER,
  columns: [
    { key: 'id', label: 'ID' },
    { key: 'user_name', label: '用户' },
    { key: 'content', label: '内容' },
    { key: 'status', label: '状态', badge: POST_BADGE },
    { key: 'created_at', label: '时间' },
  ],
  fields: [{ key: 'status', label: '状态', type: 'select', options: POST_STATUS_OPTIONS }],
  rowActions: reviewActions(GBOOK_REVIEW),
  review: GBOOK_REVIEW,
};

export const danmakuResource: ResourceConfig = {
  title: '弹幕库',
  endpoint: 'danmaku',
  idKey: 'id',
  // ListDanmaku 读 vod_id / status + page/limit 并回 total；没有 wd → 不画搜索框
  paged: true,
  search: false,
  limit: REVIEW_PAGE_SIZE,
  // 弹幕新写入待审：status=0 既是「待审」也是「屏蔽」，审核页默认只看这一档
  defaultFilter: defaultFilterOf(DANMAKU_STATUS_FILTER),
  filter: DANMAKU_STATUS_FILTER,
  columns: [
    { key: 'id', label: 'ID' },
    { key: 'vod_name', label: '影片' },
    { key: 'episode', label: '集' },
    { key: 'at', label: '时间' },
    { key: 'text', label: '内容' },
    { key: 'status', label: '状态', badge: DANMAKU_BADGE },
  ],
  fields: [
    {
      key: 'status',
      label: '状态',
      type: 'select',
      options: [
        { value: 0, label: '待审' },
        { value: 1, label: '已通过' },
        { value: 2, label: '已拒绝' },
      ],
    },
  ],
  rowActions: reviewActions(DANMAKU_REVIEW),
  review: DANMAKU_REVIEW,
  // 弹幕只有一个"删掉"能真正清走：待审的可以拒绝，刷屏的重复稿只能删
  batchDelete: { path: 'danmaku/delete' },
};
