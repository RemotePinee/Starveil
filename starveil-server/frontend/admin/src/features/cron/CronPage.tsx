import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { DataTable } from '@/components/ui/DataTable';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { Select } from '@/components/ui/Select';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';

type CronRow = {
  id: number;
  name: string;
  action: string;
  cron_expr: string;
  params: string;
  enabled: boolean;
  last_run_at: string;
  last_result: string;
  run_count: number;
};

const EMPTY_CRON: CronRow[] = [];

const ACTIONS = [
  { value: 'collect', label: '采集（参数留空采全部源）' },
  { value: 'cleanup', label: '清理过期会话' },
];

const EMPTY: CronRow = {
  id: 0,
  name: '',
  action: 'collect',
  cron_expr: '0 */6 * * *',
  /* 默认留空 = 采全部已发布源：新建一条「每 6 小时全量采一轮」不用再查源 id */
  params: '',
  enabled: true,
  last_run_at: '',
  last_result: '',
  run_count: 0,
};

/** 定时任务：后台自定义 cron 表达式、启停、立即执行。 */
export function CronPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [form, setForm] = useState<CronRow>(EMPTY);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);

  const query = useQuery({
    queryKey: ['cron'],
    queryFn: async () => (await api.get<{ list: CronRow[] }>('cron')).list ?? EMPTY_CRON,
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

  const rows = query.data ?? EMPTY_CRON;
  const load = () => queryClient.invalidateQueries({ queryKey: ['cron'] });

  async function save() {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('cron', { ...form, id: Number(form.id) || 0 });
      setForm(EMPTY);
      await load();
    } catch (err) {
      setError(errorText(err, '保存失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  async function runNow(id: number) {
    setBusy(true);
    setNotice('');
    try {
      const res = await api.post<null>('cron/run', { id });
      setNotice(res === null ? '已执行' : '已执行');
      await load();
    } catch (err) {
      setError(errorText(err, '执行失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  async function remove(id: number) {
    try {
      await api.del(`cron/${id}`);
      await load();
    } catch (err) {
      setError(errorText(err, '删除失败，请重试'));
    }
  }

  useAuthGuard(authed);


  return (
    <div className="workbench with-side">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">定时任务</h2>
          <span className="badge">{rows.length}</span>
          <span className="flex-1" />
          <button type="button" className="btn btn-ghost" onClick={() => void load()}>
            刷新
          </button>
        </div>
        <div className="pane-body">
          <DataTable
            idKey="id"
            rows={rows as unknown as Record<string, unknown>[]}
            columns={[
              { key: 'name', label: '名称', strong: true },
              { key: 'cron_expr', label: '表达式' },
              { key: 'action', label: '动作' },
              { key: 'enabled', label: '启用' },
              { key: 'last_run_at', label: '上次执行' },
              { key: 'last_result', label: '结果' },
              { key: 'run_count', label: '次数', numeric: true },
            ]}
            actions={(row) => {
              const t = row as unknown as CronRow;
              return (
                <>
                  <button
                    type="button"
                    className="rounded-chip px-2 py-1 text-xs text-fg2 hover:bg-tile2"
                    onClick={() => setForm(t)}
                  >
                    编辑
                  </button>
                  <button
                    type="button"
                    className="ml-1 rounded-chip px-2 py-1 text-xs text-lime hover:bg-tile2"
                    disabled={busy}
                    onClick={() => void runNow(t.id)}
                  >
                    执行
                  </button>
                  <button
                    type="button"
                    className="btn-danger ml-1 rounded-chip px-2 py-1 text-xs"
                    onClick={() => void remove(t.id)}
                  >
                    删除
                  </button>
                </>
              );
            }}
          />
        </div>
      </section>

      <SplitHandle target="side" />

      <section className="pane">
        <div className="pane-head">
          <h3 className="text-sm font-semibold text-fg">{form.id ? '编辑任务' : '新增任务'}</h3>
        </div>
        <div className="pane-body">
          <div className="flex flex-col gap-3 p-4">
            <label className="flex flex-col gap-1.5" htmlFor="cron-name">
              <span className="text-xs text-fg3">名称</span>
              <input
                className="ctl" id="cron-name"
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
              />
            </label>
            <label className="flex flex-col gap-1.5" htmlFor="cron-action">
              <span className="text-xs text-fg3">动作</span>
              <Select
                value={form.action}
                options={ACTIONS.map((a) => ({ value: a.value, label: a.label }))}
                onChange={(v) => setForm({ ...form, action: v })}
                ariaLabel="动作" id="cron-action"
              />
              {form.action === 'cleanup' ? (
                <span className="text-xs leading-relaxed text-fg3">
                  定时清理已过期的后台会话、7 天前后台登录日志与 48 小时前客户端频控记录。后台登录本身按 12 小时无操作 / 30 天上限实时过期，停用或删除本任务不会让登录不过期，但建议保留以免历史记录堆积。
                </span>
              ) : null}
            </label>
            <label className="flex flex-col gap-1.5" htmlFor="cron-expr">
              <span className="text-xs text-fg3">cron 表达式（分 时 日 月 周）</span>
              <input
                className="ctl" id="cron-expr"
                value={form.cron_expr}
                onChange={(e) => setForm({ ...form, cron_expr: e.target.value })}
              />
              <span className="text-xs text-fg3">例：0 */6 * * * 每 6 小时；30 2 * * * 每天 02:30</span>
            </label>
            {form.action === 'collect' ? (
              <label className="flex flex-col gap-1.5" htmlFor="cron-params">
                {/*
                  语法：<源列表>[:<最近小时数>]
                    ""      全部已发布源，全量
                    "all"   同上
                    "1,3"   只采 1 和 3 号源
                    ":24"   全部源，只采最近 24 小时更新的（增量）
                    "1,3:72" 指定源 + 最近 72 小时
                */}
                <span className="text-xs text-fg3">
                  参数（留空 = 全部源全量；1,3 = 指定源；:24 = 只采最近 24 小时更新）
                </span>
                <input
                  className="ctl" id="cron-params"
                  placeholder="留空 = 全部源全量；例：:24 表示只采最近一天的更新"
                  value={form.params}
                  onChange={(e) => setForm({ ...form, params: e.target.value })}
                />
              </label>
            ) : null}
            <label className="flex items-center justify-between text-xs text-fg3" htmlFor="cron-enabled">
              启用
              <button
                type="button" id="cron-enabled"
                role="switch"
                aria-checked={form.enabled}
                onClick={() => setForm({ ...form, enabled: !form.enabled })}
                className={`h-5 w-9 rounded-pill ${form.enabled ? 'bg-lime' : 'bg-tile2'}`}
              >
                <span
                  className={`block h-4 w-4 rounded-pill bg-canvas ${
                    form.enabled ? 'translate-x-4' : 'translate-x-0.5'
                  }`}
                />
              </button>
            </label>
          </div>
        </div>
        <div className="pane-foot">
          <button type="button" className="btn btn-ghost" onClick={() => setForm(EMPTY)}>
            清空
          </button>
          <span className="flex-1" />
          <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void save()}>
            {busy ? '保存中…' : '保存'}
          </button>
        </div>
      </section>
    </div>
  );
}
