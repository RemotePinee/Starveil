import { useCallback, useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { DataTable } from '@/components/ui/DataTable';
import { Select } from '@/components/ui/Select';
import { Toast } from '@/components/ui/Toast';
import { ImageField } from '@/features/settings/ImageField';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { ApiError, AuthError, api } from '@/lib/api';
import { useAuthGuard } from '@/lib/auth-guard';

/**
 * 消息推送：公告与推送共用一张表，靠 kind 区分语义、template 区分弹窗样式。
 *
 * 字段集对齐苹果CMS插件，客户端 v1.main/messages 直接读这些列：
 * 运营在这里配一次，列表图标、弹窗模板、按钮文案、点击跳转都不用再发版。
 */
type MessageRow = {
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
type MessageForm = {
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

const EMPTY: MessageForm = {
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

const KIND_OPTIONS = [
  { value: '1', label: '推送' },
  { value: '2', label: '公告' },
];

const TEMPLATE_OPTIONS = [
  { value: 'text', label: 'text 纯文字' },
  { value: 'notice', label: 'notice 公告卡' },
  { value: 'update', label: 'update 更新卡' },
  { value: 'card', label: 'card 整卡大图' },
];

/** 与 service 的白名单一一对应：多一个 key 客户端就没有对应图形。 */
const ICON_OPTIONS = [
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

const ACTION_OPTIONS = [
  { value: 'none', label: '不跳转' },
  { value: 'vod', label: 'vod 影片详情' },
  { value: 'type', label: 'type 分类' },
  { value: 'url', label: 'url 外链' },
];

function toForm(row: MessageRow): MessageForm {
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
function toPayload(form: MessageForm) {
  return {
    ...form,
    kind: Number(form.kind) || 2,
    action_value: form.action_value.trim(),
  };
}

/** 消息推送：左侧列表（置顶在前）+ 右侧编辑面板。 */
export function PushPage() {
  const [authed, setAuthed] = useState(true);
  const [rows, setRows] = useState<MessageRow[]>([]);
  const [form, setForm] = useState<MessageForm>(EMPTY);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const res = await api.get<{ list: MessageRow[] }>('messages');
      setRows(res.list ?? []);
      setAuthed(true);
      setError('');
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(err instanceof ApiError ? err.message : '加载失败');
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  // 前端先拦一道，服务端同样的规则还会再校验一次（这里只为即时提示）
  const contentMissing = form.template === 'text' && form.content.trim() === '';
  const badURL = form.action_type === 'url' && !/^https?:\/\//i.test(form.action_value.trim());
  const badID =
    (form.action_type === 'vod' || form.action_type === 'type') &&
    !/^[0-9]+$/.test(form.action_value.trim());

  async function save() {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('messages', toPayload(form));
      setNotice('已保存并发布');
      setForm(EMPTY);
      await load();
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(err instanceof ApiError ? err.message : '保存失败');
    } finally {
      setBusy(false);
    }
  }

  async function remove(id: number) {
    setNotice('');
    try {
      await api.del(`messages/${id}`);
      if (form.id === id) setForm(EMPTY);
      await load();
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(err instanceof ApiError ? err.message : '删除失败');
    }
  }

  useAuthGuard(authed);

  return (
    <div className="workbench with-list">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">消息推送</h2>
          <span className="badge">{rows.length}</span>
          {error ? <span className="text-mini text-tomato">{error}</span> : null}
          <span className="flex-1" />
          <button type="button" className="btn btn-ghost" onClick={() => setForm(EMPTY)}>
            新增
          </button>
          <button type="button" className="btn btn-ghost" onClick={() => void load()}>
            刷新
          </button>
        </div>
        <div className="pane-body">
          <DataTable
            idKey="id"
            rows={rows as unknown as Record<string, unknown>[]}
            columns={[
              { key: 'id', label: 'ID' },
              {
                key: 'kind',
                label: '类型',
                width: 'w-20',
                render: (row) => <KindBadge kind={Number(row.kind)} />,
              },
              { key: 'title', label: '标题', strong: true },
              { key: 'template', label: '模板', width: 'w-24' },
              { key: 'created_at', label: '时间' },
            ]}
            actions={(row) => {
              const m = row as unknown as MessageRow;
              return (
                <>
                  <button
                    type="button"
                    className="rounded-chip px-2 py-1 text-mini text-fg2 hover:bg-tile2"
                    onClick={() => setForm(toForm(m))}
                  >
                    编辑
                  </button>
                  <button
                    type="button"
                    className="btn-danger ml-1 rounded-chip px-2 py-1 text-mini"
                    disabled={busy}
                    onClick={() => void remove(m.id)}
                  >
                    删除
                  </button>
                </>
              );
            }}
          />
        </div>
      </section>

      <SplitHandle target="list" />

      <section className="pane">
        <div className="pane-head">
          <h3 className="text-sm font-semibold text-fg">
            {form.id ? `编辑消息 #${form.id}` : '新增消息'}
          </h3>
          {form.pinned ? <span className="badge badge-ok">置顶</span> : null}
          {form.forced ? <span className="badge badge-warn">强制弹出</span> : null}
        </div>
        <div className="pane-body">
          {/* 编辑区不铺满：字段本来就少，拉太宽会让两列拉得很散，右侧留白更难看 */}
          <div className="grid max-w-4xl grid-cols-2 gap-3 p-4">
            <Field label="类型">
              <Select
                value={form.kind}
                options={KIND_OPTIONS}
                onChange={(v) => setForm({ ...form, kind: v })}
                ariaLabel="类型"
              />
            </Field>
            <Field label="弹窗模板">
              <Select
                value={form.template}
                options={TEMPLATE_OPTIONS}
                onChange={(v) => setForm({ ...form, template: v })}
                ariaLabel="弹窗模板"
              />
            </Field>

            <Field label="标题（列表里显示这一条）">
              <input
                className="ctl"
                value={form.title}
                onChange={(e) => setForm({ ...form, title: e.target.value })}
              />
            </Field>
            <Field label="按钮文案 cta" hint="留空按类型取默认值：公告「我知道了」/ 推送「立即查看」">
              <input
                className="ctl"
                value={form.cta}
                onChange={(e) => setForm({ ...form, cta: e.target.value })}
              />
            </Field>

            <Field label="图标 icon">
              <Select
                value={form.icon}
                options={ICON_OPTIONS}
                onChange={(v) => setForm({ ...form, icon: v })}
                ariaLabel="图标"
              />
            </Field>
            <Field label="角标 badge" hint="卡片左上角药丸文字，留空不显示">
              <input
                className="ctl"
                value={form.badge}
                onChange={(e) => setForm({ ...form, badge: e.target.value })}
              />
            </Field>

            {/*
              * 封面只有「卡片模板」用得上：text/notice/update 客户端画的是
              * 纯文字弹窗，填了也不显示，所以跟着模板出现。
              */}
            {form.template === 'card' ? (
              <div className="col-span-2">
                <Field label="封面 cover" hint="卡片模板的背景图；留空退回纯文字排版">
                  <ImageField
                    value={form.cover}
                    onChange={(v) => setForm({ ...form, cover: v })}
                    ariaLabel="封面"
                  />
                </Field>
              </div>
            ) : null}

            <div className="col-span-2">
              <Field label="正文 content">
                <textarea
                  className="ctl"
                  rows={5}
                  value={form.content}
                  onChange={(e) => setForm({ ...form, content: e.target.value })}
                />
                {contentMissing ? (
                  <span className="text-micro text-tomato">text 模板必须填写正文，否则客户端弹出的是一张空卡</span>
                ) : null}
              </Field>
            </div>

            <Field label="点击行为">
              <Select
                value={form.action_type}
                options={ACTION_OPTIONS}
                onChange={(v) => setForm({ ...form, action_type: v })}
                ariaLabel="点击行为"
              />
            </Field>
            <Field label="跳转参数" hint="vod/type 填数字 id，url 填完整地址">
              <input
                className="ctl"
                value={form.action_value}
                disabled={form.action_type === 'none'}
                onChange={(e) => setForm({ ...form, action_value: e.target.value })}
              />
              {badURL ? (
                <span className="text-micro text-tomato">url 跳转必须以 http:// 或 https:// 开头</span>
              ) : null}
              {badID ? <span className="text-micro text-tomato">这里要填数字 id</span> : null}
            </Field>

            <Toggle
              label="强制弹出（关不掉）"
              on={form.forced}
              onChange={(v) => setForm({ ...form, forced: v })}
            />
            <Toggle
              label="置顶"
              on={form.pinned}
              onChange={(v) => setForm({ ...form, pinned: v })}
            />
          </div>
        </div>
        <div className="pane-foot">
          <span className="text-micro text-fg3">保存即发布，客户端下一次拉列表就能看到</span>
          <span className="flex-1" />
          <button type="button" className="btn btn-ghost" onClick={() => setForm(EMPTY)}>
            清空
          </button>
          <button
            type="button"
            className="btn btn-primary"
            disabled={busy || form.title.trim() === '' || contentMissing || badURL || badID}
            onClick={() => void save()}
          >
            {busy ? '保存中…' : '保存并发布'}
          </button>
        </div>
      </section>

      <Toast text={notice} />
    </div>
  );
}

/** KindBadge 固定宽度，避免「推送 / 公告」字数不同把标题列推来推去。 */
function KindBadge({ kind }: { kind: number }) {
  return kind === 1 ? (
    <span className="badge badge-warn">推送</span>
  ) : (
    <span className="badge badge-ok">公告</span>
  );
}

function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: ReactNode;
}) {
  return (
    <label className="flex flex-col gap-1.5">
      <span className="text-mini text-fg3">{label}</span>
      {children}
      {hint ? <span className="text-micro text-fg3">{hint}</span> : null}
    </label>
  );
}

function Toggle({
  label,
  on,
  onChange,
}: {
  label: string;
  on: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <div className="flex items-center justify-between">
      <span className="text-mini text-fg3">{label}</span>
      <button
        type="button"
        role="switch"
        aria-checked={on}
        onClick={() => onChange(!on)}
        className={`h-5 w-9 shrink-0 rounded-pill transition-colors ${on ? 'bg-lime' : 'bg-tile2'}`}
      >
        <span
          className={`block h-4 w-4 rounded-pill bg-canvas transition-transform ${
            on ? 'translate-x-4' : 'translate-x-0.5'
          }`}
        />
      </button>
    </div>
  );
}
