import { useCallback, useEffect, useMemo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { DataTable } from '@/components/ui/DataTable';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { Select } from '@/components/ui/Select';
import { Switch } from '@/components/ui/Switch';
import { Tooltip } from '@/components/ui/Tooltip';
import { useConfirm } from '@/components/ui/ConfirmDialog';
import { useToast } from '@/components/ui/Toast';
import { AuthError, api } from '@/lib/api';
import { useAuthGuard } from '@/lib/auth-guard';
import { errorText } from '@/lib/errors';
import {
  ACTION_LABEL,
  TASK_ACTION_OPTIONS,
  draftFromTaskRow,
  emptyTaskDraft,
  formatTaskTarget,
  validateTaskDraft,
  type TaskAction,
  type TaskDraft,
  type TaskRow,
} from './taskModel';

const FILTERS = [
  { key: 'all', label: '全部' },
  { key: 'enabled', label: '已启用' },
  { key: 'disabled', label: '已停用' },
] as const;

const EMPTY_TASKS: TaskRow[] = [];

/** 今日任务配置页：左列表 + 右编辑器（签到/分享/观看直领积分规则统一在「系统 → 设置」维护）。 */
export function TasksPage() {
  const queryClient = useQueryClient();
  const confirm = useConfirm();
  const toast = useToast();
  const [authed, setAuthed] = useState(true);
  const [filter, setFilter] = useState<'all' | 'enabled' | 'disabled'>('all');
  const [draft, setDraft] = useState<TaskDraft>(() => emptyTaskDraft(1));

  const onAuthError = useCallback((err: unknown) => {
    if (err instanceof AuthError) setAuthed(false);
    else toast.error(errorText(err, '加载失败，请重试'));
  }, [toast]);

  const query = useQuery({
    queryKey: ['tasks'],
    queryFn: async () => (await api.get<{ list: TaskRow[] }>('tasks')).list ?? EMPTY_TASKS,
  });

  useEffect(() => {
    if (query.isSuccess) setAuthed(true);
  }, [query.isSuccess]);

  useEffect(() => {
    if (query.error) onAuthError(query.error);
  }, [query.error, onAuthError]);

  useAuthGuard(authed);

  const rows = query.data ?? EMPTY_TASKS;

  const counts = useMemo(() => {
    let enabled = 0;
    let disabled = 0;
    for (const r of rows) {
      if (r.task_status === 1) enabled += 1;
      else disabled += 1;
    }
    return { all: rows.length, enabled, disabled };
  }, [rows]);

  const shown = useMemo(() => {
    if (filter === 'enabled') return rows.filter((r) => r.task_status === 1);
    if (filter === 'disabled') return rows.filter((r) => r.task_status === 0);
    return rows;
  }, [rows, filter]);

  const resetForm = () => setDraft(emptyTaskDraft(rows.length + 1));

  const saveMutation = useMutation({
    mutationFn: () => {
      const msg = validateTaskDraft(draft);
      if (msg) throw new Error(msg);
      return api.post<{ id: number }>('tasks', {
        id: draft.id,
        task_name: draft.task_name.trim(),
        task_type: draft.task_type,
        task_action: draft.task_action,
        task_icon: '',
        task_desc: draft.task_desc.trim(),
        task_points: Number(draft.task_points),
        task_target: Number(draft.task_target),
        task_sort: Number(draft.task_sort),
        task_status: draft.task_status,
      });
    },
    onSuccess: () => {
      toast.success(draft.id > 0 ? '已更新今日任务' : '已新增今日任务');
      resetForm();
      void queryClient.invalidateQueries({ queryKey: ['tasks'] });
    },
    onError: (err) => toast.error(errorText(err, '保存任务失败')),
  });

  const toggleMutation = useMutation({
    mutationFn: ({ id, status }: { id: number; status: number }) =>
      api.post('tasks/status', { id, status }),
    onSuccess: (_data, vars) => {
      toast.success(vars.status === 1 ? '任务已启用' : '任务已停用');
      void queryClient.invalidateQueries({ queryKey: ['tasks'] });
    },
    onError: (err) => toast.error(errorText(err, '切换状态失败')),
  });

  const deleteMutation = useMutation({
    mutationFn: (id: number) => api.del(`tasks/${id}`),
    onSuccess: (_data, id) => {
      toast.success('任务已删除');
      if (draft.id === id) resetForm();
      void queryClient.invalidateQueries({ queryKey: ['tasks'] });
    },
    onError: (err) => toast.error(errorText(err, '删除任务失败')),
  });

  async function handleDelete(row: TaskRow) {
    const ok = await confirm({
      title: `删除任务「${row.task_name}」？`,
      body: '删除后客户端今日任务列表将不再展示该项；如只是临时下线建议改用右侧状态开关。',
      okText: '删除',
      danger: true,
    });
    if (!ok) return;
    deleteMutation.mutate(row.id);
  }

  return (
    <div className="workbench with-side">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">今日任务</h2>
          <span className="badge">{rows.length}</span>
          <span className="flex-1" />
          <Tooltip text="前往「系统设置 → 付费墙与试看」配置单集价格，以及签到/分享/观看步长的直接发分规则；本页只管每日任务清单。">
            <Link to="/settings" hash="g-付费墙与试看" className="btn btn-ghost">
              付费墙与积分设置
            </Link>
          </Tooltip>
          <button type="button" className="btn btn-ghost" onClick={resetForm}>
            新建任务
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-2 px-4 py-2">
          {FILTERS.map((item) => {
            const active = filter === item.key;
            return (
              <button
                key={item.key}
                type="button"
                onClick={() => setFilter(item.key)}
                className={`flex items-baseline gap-1.5 rounded-chip px-2.5 py-1 text-mini transition-colors ${
                  active ? 'bg-tile2 text-fg' : 'text-fg3 hover:bg-tile2 hover:text-fg2'
                }`}
              >
                <span className="text-sm font-semibold tabular-nums">{counts[item.key]}</span>
                <span>{item.label}</span>
              </button>
            );
          })}
        </div>

        <div className="pane-body">
          <DataTable
            idKey="id"
            rows={shown as unknown as Record<string, unknown>[]}
            columns={[
              {
                key: 'task_name',
                label: '任务',
                strong: true,
                render: (row) => {
                  const t = row as unknown as TaskRow;
                  const tip = t.task_desc ? `${t.task_name}：${t.task_desc}` : t.task_name;
                  return (
                    <Tooltip text={tip}>
                      <span className="block truncate font-medium text-fg">
                        <span className="mr-1.5 font-mono text-mini text-fg3">#{t.task_sort}</span>
                        {t.task_name}
                        {t.task_desc ? (
                          <span className="ml-2 text-mini font-normal text-fg3">{t.task_desc}</span>
                        ) : null}
                      </span>
                    </Tooltip>
                  );
                },
              },
              {
                key: 'task_action',
                label: '动作与目标',
                width: 'w-32',
                render: (row) => {
                  const t = row as unknown as TaskRow;
                  const actionLabel = ACTION_LABEL[String(t.task_action)] ?? String(t.task_action);
                  const shortAction =
                    t.task_action === 'sign' ? '签到' : t.task_action === 'watch' ? '观看' : t.task_action === 'share' ? '分享' : actionLabel;
                  const targetLabel = formatTaskTarget(String(t.task_action), Number(t.task_target ?? 1));
                  const detailTip =
                    t.task_action === 'watch'
                      ? `${actionLabel}：累计观看 ${t.task_target} 秒（${targetLabel}）`
                      : `${actionLabel}：每日完成 ${targetLabel}`;
                  return (
                    <Tooltip text={detailTip}>
                      <span className="badge">
                        {shortAction} · {targetLabel}
                      </span>
                    </Tooltip>
                  );
                },
              },
              {
                key: 'task_points',
                label: '奖励',
                numeric: true,
                width: 'w-20',
                render: (row) => `+${String(row.task_points ?? 0)} 分`,
              },
              {
                key: 'today_completed',
                label: '今日达标/领',
                numeric: true,
                width: 'w-24',
                render: (row) =>
                  `${String(row.today_completed ?? 0)} / ${String(row.today_claimed ?? 0)}`,
              },
              {
                key: 'task_status',
                label: '启用',
                width: 'w-16',
                render: (row) => {
                  const t = row as unknown as TaskRow;
                  return (
                    <Switch
                      checked={t.task_status === 1}
                      label={`切换任务 ${t.task_name} 状态`}
                      disabled={toggleMutation.isPending}
                      onChange={(next) =>
                        toggleMutation.mutate({ id: t.id, status: next ? 1 : 0 })
                      }
                    />
                  );
                },
              },
            ]}
            actions={(row) => {
              const t = row as unknown as TaskRow;
              return (
                <>
                  <button
                    type="button"
                    className="row-act"
                    onClick={() => setDraft(draftFromTaskRow(t))}
                  >
                    编辑
                  </button>
                  <button
                    type="button"
                    className="row-act row-act-danger ml-1"
                    onClick={() => void handleDelete(t)}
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
          <h3 className="text-sm font-semibold text-fg">
            {draft.id > 0 ? `编辑任务 #${draft.id}` : '新建任务'}
          </h3>
          <span className="flex-1" />
          <span className="text-mini text-fg3">保存后即时同步 App 与 Web</span>
        </div>

        <div className="pane-body">
          <div className="flex flex-col gap-3 p-4">
            <label className="flex flex-col gap-1.5" htmlFor="task-name">
              <span className="text-xs text-fg3">任务名称</span>
              <input
                id="task-name"
                className="ctl"
                maxLength={40}
                placeholder="例如：每日签到、观看 30 分钟"
                value={draft.task_name}
                onChange={(e) => setDraft((d) => ({ ...d, task_name: e.target.value }))}
              />
            </label>

            <label className="flex flex-col gap-1.5" htmlFor="task-action">
              <span className="text-xs text-fg3">触发动作</span>
              <Select
                id="task-action"
                value={draft.task_action}
                options={TASK_ACTION_OPTIONS}
                ariaLabel="触发动作"
                onChange={(next) => {
                  const action = next as TaskAction;
                  setDraft((d) => ({
                    ...d,
                    task_action: action,
                    task_target:
                      action === 'watch'
                        ? d.task_action === 'watch'
                          ? d.task_target
                          : '1800'
                        : '1',
                  }));
                }}
              />
            </label>

            <div className="grid grid-cols-2 gap-3">
              <label className="flex flex-col gap-1.5" htmlFor="task-points">
                <span className="text-xs text-fg3">奖励积分</span>
                <input
                  id="task-points"
                  className="ctl"
                  inputMode="numeric"
                  value={draft.task_points}
                  onChange={(e) => setDraft((d) => ({ ...d, task_points: e.target.value }))}
                />
              </label>

              <label className="flex flex-col gap-1.5" htmlFor="task-target">
                <span className="text-xs text-fg3">
                  {draft.task_action === 'watch' ? '目标秒数' : '目标次数'}
                </span>
                <input
                  id="task-target"
                  className="ctl"
                  inputMode="numeric"
                  value={draft.task_target}
                  onChange={(e) => setDraft((d) => ({ ...d, task_target: e.target.value }))}
                />
              </label>
            </div>

            {draft.task_action === 'watch' && Number(draft.task_target) > 0 ? (
              <p className="text-mini text-fg3">
                约合 {(Number(draft.task_target) / 60).toFixed(Number(draft.task_target) % 60 === 0 ? 0 : 1)} 分钟连续或累计观看时长。
              </p>
            ) : null}

            <label className="flex flex-col gap-1.5" htmlFor="task-desc">
              <span className="text-xs text-fg3">任务说明</span>
              <input
                id="task-desc"
                className="ctl"
                maxLength={120}
                placeholder="可选，用于运营备注或任务副标题"
                value={draft.task_desc}
                onChange={(e) => setDraft((d) => ({ ...d, task_desc: e.target.value }))}
              />
            </label>

            <div className="grid grid-cols-2 items-center gap-3">
              <label className="flex flex-col gap-1.5" htmlFor="task-sort">
                <span className="text-xs text-fg3">排序（越小越靠前）</span>
                <input
                  id="task-sort"
                  className="ctl"
                  inputMode="numeric"
                  value={draft.task_sort}
                  onChange={(e) => setDraft((d) => ({ ...d, task_sort: e.target.value }))}
                />
              </label>

              <div className="flex flex-col gap-1.5">
                <span className="text-xs text-fg3">启用状态</span>
                <div className="flex h-9 items-center gap-2">
                  <Switch
                    checked={draft.task_status === 1}
                    label="启用任务"
                    onChange={(checked) =>
                      setDraft((d) => ({ ...d, task_status: checked ? 1 : 0 }))
                    }
                  />
                  <span className="text-xs text-fg2">
                    {draft.task_status === 1 ? '已启用' : '已停用'}
                  </span>
                </div>
              </div>
            </div>
          </div>
        </div>

        <div className="pane-foot">
          {draft.id > 0 ? (
            <button type="button" className="btn btn-ghost" onClick={resetForm}>
              取消编辑
            </button>
          ) : null}
          <span className="flex-1" />
          <button
            type="button"
            className="btn btn-primary"
            disabled={saveMutation.isPending}
            onClick={() => saveMutation.mutate()}
          >
            {saveMutation.isPending ? '保存中…' : draft.id > 0 ? '保存修改' : '新增任务'}
          </button>
        </div>
      </section>
    </div>
  );
}
