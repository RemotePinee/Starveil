/*
 * 推送消息的表单模型与枚举。
 *
 * 从 PushPage.tsx 拆出来：这些是纯数据定义与转换，和渲染无关，
 * 混在组件文件里会把页面推到 450 行上限之上。
 */

export type MessageRow = {
  id: number;
  kind: number;
  template: string;
  title: string;
  cta: string;
  content: string;
  icon: string;
  badge: string;
  cover: string;
  action_type: string;
  action_value: string;
  forced: boolean;
  pinned: boolean;
  published_at: string;
  created_at: string;
};

/** 表单里所有枚举都按 string 存：Select 只认字符串，提交时再转回数字。 */
export type MessageForm = {
  id: number;
  kind: string;
  template: string;
  title: string;
  cta: string;
  icon: string;
  badge: string;
  cover: string;
  content: string;
  action_type: string;
  action_value: string;
  forced: boolean;
  pinned: boolean;
};

export const EMPTY: MessageForm = {
  id: 0,
  kind: '2',
  template: 'text',
  title: '',
  cta: '',
  icon: '',
  badge: '',
  cover: '',
  content: '',
  action_type: 'none',
  action_value: '',
  forced: false,
  pinned: false,
};

export const KIND_OPTIONS = [
  { value: '1', label: '推送' },
  { value: '2', label: '公告' },
];

export const TEMPLATE_OPTIONS = [
  { value: 'text', label: 'text 纯文字' },
  { value: 'notice', label: 'notice 公告卡' },
  { value: 'update', label: 'update 更新卡' },
  { value: 'card', label: 'card 整卡大图' },
];

/** 与 service 的白名单一一对应：多一个 key 客户端就没有对应图形。 */
export const ICON_OPTIONS = [
  { value: '', label: '不带图标' },
  { value: 'fire', label: 'fire 火热' },
  { value: 'gift', label: 'gift 福利' },
  { value: 'crown', label: 'crown 会员' },
  { value: 'timer', label: 'timer 限时' },
  { value: 'tool', label: 'tool 维护' },
  { value: 'lantern', label: 'lantern 节日' },
  { value: 'star', label: 'star 推荐' },
  { value: 'film', label: 'film 影视' },
  { value: 'notice', label: 'notice 通知' },
  { value: 'gem', label: 'gem 积分' },
];

export const ACTION_OPTIONS = [
  { value: 'none', label: '不跳转' },
  { value: 'vod', label: 'vod 影片详情' },
  { value: 'type', label: 'type 分类' },
  { value: 'url', label: 'url 外链' },
];

export function toForm(row: MessageRow): MessageForm {
  return {
    id: row.id,
    kind: String(row.kind),
    template: row.template || 'text',
    title: row.title,
    cta: row.cta,
    icon: row.icon,
    badge: row.badge,
    cover: row.cover,
    content: row.content,
    action_type: row.action_type || 'none',
    action_value: row.action_value,
    forced: Boolean(row.forced),
    pinned: Boolean(row.pinned),
  };
}

/** 表单 → 请求体：kind 转数字，其余原样。 */
export function toPayload(form: MessageForm) {
  return {
    ...form,
    kind: Number(form.kind) || 2,
    action_value: form.action_value.trim(),
  };
}
