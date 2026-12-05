import { useEffect, useState } from 'react';
import type { ReactNode } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { DataTable } from '@/components/ui/DataTable';
import { Select } from '@/components/ui/Select';
import { ImageField } from '@/features/settings/ImageField';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { FieldLabel } from '@/components/ui/Tooltip';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import {
  ACTION_OPTIONS,
  EMPTY,
  ICON_OPTIONS,
  KIND_OPTIONS,
  TEMPLATE_OPTIONS,
  toForm,
  toPayload,
  type MessageForm,
  type MessageRow,
} from './push-form';

const EMPTY_MESSAGES: MessageRow[] = [];

/**
 * 消息推送：公告与推送共用一张表，靠 kind 区分语义、template 区分弹窗样式。
 *
 * 字段集对齐苹果CMS插件，客户端 v1.main/messages 直接读这些列：
 * 运营在这里配一次，列表图标、弹窗模板、按钮文案、点击跳转都不用再发版。
 */
/** 消息推送：左侧列表（置顶在前）+ 右侧编辑面板。 */
export function PushPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [form, setForm] = useState<MessageForm>(EMPTY);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);

  const query = useQuery({
    queryKey: ['messages'],
    queryFn: async () => (await api.get<{ list: MessageRow[] }>('messages')).list ?? EMPTY_MESSAGES,
  });

  useEffect(() => {
    if (query.isSuccess) {
      setAuthed(true);
      setError('');
    }
  }, [query.isSuccess]);

  useEffect(() => {
    if (!query.error) return;
    if (query.error instanceof AuthError) setAuthed(false);
    else setError(errorText(query.error, '加载失败，请重试'));
  }, [query.error]);

  const rows = query.data ?? EMPTY_MESSAGES;
  const load = () => queryClient.invalidateQueries({ queryKey: ['messages'] });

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
      else setError(errorText(err, '保存失败，请重试'));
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
      else setError(errorText(err, '删除失败，请重试'));
    }
  }

  useAuthGuard(authed);


  return (
    <div className="workbench with-list">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">消息推送</h2>
          <span className="badge">{rows.length}</span>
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

            <Field label="标题" hint="列表里显示这一条">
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
              <Field label="正文 content" hint="text 模板必须填写正文，否则客户端弹出的是一张空卡">
                <textarea
                  className="ctl"
                  rows={5}
                  value={form.content}
                  onChange={(e) => setForm({ ...form, content: e.target.value })}
                />
                {form.title.trim() !== '' && contentMissing ? (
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
              label="强制弹出"
              hint="开启后客户端弹窗无法关闭"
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
    <div className="flex flex-col gap-1.5">
      <FieldLabel label={label} hint={hint} />
      {children}
    </div>
  );
}

function Toggle({
  label,
  hint,
  on,
  onChange,
}: {
  label: string;
  hint?: string;
  on: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <div className="flex items-center justify-between">
      <FieldLabel label={label} hint={hint} />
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
