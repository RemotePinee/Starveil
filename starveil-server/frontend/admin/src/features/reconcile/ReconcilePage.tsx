import { useEffect, useState } from 'react';
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { DataTable } from '@/components/ui/DataTable';
import { Select } from '@/components/ui/Select';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { RECONCILE_COLUMNS } from './reconcile-columns';
import {
  RECONCILE_KIND_OPTIONS,
  reconcileRunErrorText,
  yesterday,
  type ReconcileRow,
} from './reconcile-utils';

/** 与退款/提现页一致：后端 limit 超过 100 会被重置，20 是后台统一的每页条数。 */
const LIMIT = 20;
const EMPTY_RECONCILE: ReconcileRow[] = [];

type RunResult = { day: string; checked: number; diffs: number };

/**
 * 对账差异：本地订单与支付平台的账对不上的地方。
 *
 * 页面刻意只读。差异的处置要么动钱（补单）、要么动用户权益（收回/退款），
 * 都有各自的正规入口（退款走 /refunds，补单走订单页）。这里给出的是
 * 「下一步做什么」，不是「一键修好」——自动补发金额不符的单子等于把钱送出去。
 */
export function ReconcilePage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  // 默认昨天：昨天的账才是完整的，今天还在收单
  const [day, setDay] = useState(() => yesterday());
  const [kind, setKind] = useState('');
  const [page, setPage] = useState(1);
  const [result, setResult] = useState<RunResult | null>(null);
  const [running, setRunning] = useState(false);
  const [error, setError] = useState('');
  // 错误走右下角浮层：留在页面里会顶动表格布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);

  const query = useQuery({
    queryKey: ['reconcile', day, kind, page],
    queryFn: () => {
      const q = new URLSearchParams({ page: String(page), limit: String(LIMIT) });
      // day 为空 = 全部日期（后端同样不筛）：先看总量，再按天追
      if (day !== '') q.set('day', day);
      if (kind !== '') q.set('kind', kind);
      return api.get<{ list: ReconcileRow[]; total: number }>(`reconcile?${q.toString()}`);
    },
    placeholderData: keepPreviousData,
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
    else setError(errorText(query.error, '差异列表加载失败，请重试'));
  }, [query.error]);

  useAuthGuard(authed);

  const rows = query.data?.list ?? EMPTY_RECONCILE;
  const total = query.data?.total ?? 0;
  const load = () => queryClient.invalidateQueries({ queryKey: ['reconcile'] });
  const pageCount = Math.max(1, Math.ceil(total / LIMIT));

  async function run() {
    // 日期框空着时按昨天跑（后端也是这个默认），跑完把日期填上，
    // 免得「跑完了却不知道跑的是哪天」。
    const target = day === '' ? yesterday() : day;
    setRunning(true);
    setError('');
    try {
      const res = await api.post<{ checked: number; diffs: number }>('reconcile/run', {
        day: target,
      });
      setResult({ day: target, checked: res.checked, diffs: res.diffs });
      // 跑完回到「这一天 + 全部类型 + 第一页」：刚生成的差异才是要看的东西
      setDay(target);
      setKind('');
      setPage(1);
      await load();
      toast.success(`对账完成：核对 ${res.checked} 笔，发现 ${res.diffs} 条差异`);
    } catch (err) {
      setError(reconcileRunErrorText(err));
    } finally {
      setRunning(false);
    }
  }

  return (
    <div className="workbench">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">对账差异</h2>
          <span className="badge">{total}</span>
          <span className="flex-1" />
          {result ? (
            <span className="text-mini text-fg2">
              {result.day} 核对 <b className="text-fg">{result.checked}</b> 笔，差异{' '}
              <b className={result.diffs > 0 ? 'text-tomato' : 'text-success'}>{result.diffs}</b>{' '}
              条
            </span>
          ) : null}
          <button type="button" className="btn btn-ghost" onClick={() => void load()}>
            刷新
          </button>
        </div>

        <div className="flex flex-wrap items-end gap-2 border-b border-line/40 px-4 py-3">
          <label className="flex flex-col gap-1.5" htmlFor="reconcile-day">
            <span className="text-xs text-fg3">归属日</span>
            {/* 原生日期控件宽度是 100%，套一层定宽容器，不然会把整行撑开 */}
            <div className="w-40">
              <input
                id="reconcile-day"
                type="date"
                className="ctl"
                value={day}
                onChange={(e) => {
                  setDay(e.target.value);
                  setPage(1);
                }}
              />
            </div>
          </label>
          <button
            type="button"
            className="btn btn-ghost"
            onClick={() => {
              setDay('');
              setPage(1);
            }}
          >
            全部日期
          </button>
          <button
            type="button"
            className="btn btn-primary"
            disabled={running}
            onClick={() => void run()}
          >
            {running ? '对账中…' : '立即对账'}
          </button>
          <span className="text-mini text-fg3">
            对账按天跑，用的是「支付渠道」里配置的商户参数，未配置时会失败
          </span>
        </div>

        <div className="flex flex-wrap items-center gap-2 px-4 py-2">
          <span className="text-xs text-fg3">类型</span>
          <Select
            id="reconcile-kind"
            ariaLabel="按差异类型筛选"
            className="w-56"
            compact
            value={kind}
            options={RECONCILE_KIND_OPTIONS}
            onChange={(v) => {
              setKind(v);
              setPage(1);
            }}
          />
          <span className="flex-1" />
          <span className="text-mini text-fg3">
            差异只展示、不自动修复：补单、退款、收回权益都会动钱与用户权益，先核实再处理
          </span>
        </div>

        <div className="pane-body">
          <DataTable
            idKey="id"
            rows={rows}
            columns={RECONCILE_COLUMNS}
            empty="没有差异，这一天的账是平的"
          />
        </div>

        <div className="pane-foot">
          <span className="text-xs text-fg3">共 {total} 条</span>
          <span className="flex-1" />
          <button
            type="button"
            className="btn btn-ghost btn-sm"
            disabled={page <= 1}
            onClick={() => setPage((p) => Math.max(1, p - 1))}
          >
            上一页
          </button>
          <button
            type="button"
            className="btn btn-ghost btn-sm"
            disabled={page >= pageCount}
            onClick={() => setPage((p) => p + 1)}
          >
            下一页
          </button>
          <span className="text-xs text-fg3">
            第 {page} / {pageCount} 页
          </span>
        </div>
      </section>
    </div>
  );
}
