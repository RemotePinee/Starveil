import { useCallback, useEffect, useState } from 'react';
import { DataTable } from '@/components/ui/DataTable';
import { Toast } from '@/components/ui/Toast';
import { ApiError, AuthError, api } from '@/lib/api';
import { useAuthGuard } from '@/lib/auth-guard';

type Withdraw = {
  id: number;
  username: string;
  amount: number;
  method: string;
  account_info: string;
  realname: string;
  status: string;
  remark: string;
  created_at: string;
};

type Action = 'approve' | 'reject' | 'pay';

/** 后端 Withdraws 服务把 limit>100 重置成 20，这里就用 20，翻页数字才对得上。 */
const LIMIT = 20;

const FILTERS = [
  { key: 'all', label: '全部' },
  { key: 'pending', label: '待审核' },
  { key: 'approved', label: '已通过' },
  { key: 'rejected', label: '已拒绝' },
];

/**
 * 提现审核：通过 / 拒绝（拒绝要填备注，二次确认）/ 已通过的标记打款。
 *
 * 拒绝会在后端事务里把积分退回账号，所以备注不是可选装饰——先写理由再确认。
 */
export function WithdrawPage() {
  const [authed, setAuthed] = useState(true);
  const [rows, setRows] = useState<Withdraw[]>([]);
  const [total, setTotal] = useState(0);
  const [status, setStatus] = useState('all');
  const [page, setPage] = useState(1);
  const [rejectID, setRejectID] = useState(0);
  const [remark, setRemark] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const filter = status === 'all' ? '' : `&status=${status}`;
      const res = await api.get<{ list: Withdraw[]; total: number }>(
        `withdraws?page=${page}&limit=${LIMIT}${filter}`,
      );
      setRows(res.list ?? []);
      setTotal(res.total ?? 0);
      setAuthed(true);
      setError('');
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(err instanceof ApiError ? err.message : '加载失败');
    }
  }, [page, status]);

  useEffect(() => {
    void load();
  }, [load]);

  useAuthGuard(authed);

  const pageCount = Math.max(1, Math.ceil(total / LIMIT));

  function choose(next: string) {
    setStatus(next);
    setPage(1);
    setRejectID(0);
    setRemark('');
  }

  function startReject(w: Withdraw) {
    setRejectID(w.id);
    setRemark('');
    setError('');
    setNotice('');
  }

  function cancelReject() {
    setRejectID(0);
    setRemark('');
  }

  async function review(w: Withdraw, action: Action) {
    const text = action === 'reject' ? remark.trim() : w.remark;
    if (action === 'reject' && text === '') {
      setError('拒绝提现必须填写备注');
      return;
    }
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('withdraws/review', { id: w.id, action, remark: text });
      const done = { approve: '已通过', reject: '已拒绝', pay: '已标记打款' }[action];
      setNotice(`${done} #${w.id}`);
      cancelReject();
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '审核失败');
    } finally {
      setBusy(false);
    }
  }

  return (
    <>
      <div className="workbench">
        <section className="pane">
          <div className="pane-head">
            <h2 className="text-sm font-semibold text-fg">提现审核</h2>
            <span className="badge">{total}</span>
            {error ? <span className="text-xs text-tomato">{error}</span> : null}
            <span className="flex-1" />
            <button type="button" className="btn btn-ghost" onClick={() => void load()}>
              刷新
            </button>
            <a
              className="btn btn-ghost"
              href={
                status === 'all'
                  ? '/admin/api/withdraws/export'
                  : `/admin/api/withdraws/export?status=${status}`
              }
              download
            >
              导出 CSV
            </a>
          </div>

          <div className="flex flex-wrap items-center gap-2 px-4 py-2">
            {FILTERS.map((f) => {
              const active = status === f.key;
              return (
                <button
                  key={f.key}
                  type="button"
                  className={[
                    'rounded-chip px-2.5 py-1 text-mini transition-colors',
                    active ? 'bg-tile2 text-fg' : 'text-fg3 hover:bg-tile2 hover:text-fg2',
                  ].join(' ')}
                  onClick={() => choose(f.key)}
                >
                  {f.label}
                </button>
              );
            })}
            {rejectID !== 0 ? (
              <span className="text-mini text-fg3">填写备注后点「确认」拒绝 #{rejectID}</span>
            ) : null}
          </div>

          <div className="pane-body">
            <DataTable
              idKey="id"
              rows={rows as unknown as Record<string, unknown>[]}
              columns={[
                { key: 'id', label: 'ID' },
                { key: 'username', label: '用户', strong: true },
                {
                  key: 'amount',
                  label: '金额',
                  numeric: true,
                  width: 'w-24',
                  render: (row) => `¥${Number(row.amount).toFixed(2)}`,
                },
                {
                  key: 'method',
                  label: '方式',
                  width: 'w-20',
                  render: (row) => methodLabel(String(row.method)),
                },
                { key: 'realname', label: '姓名', width: 'w-24' },
                { key: 'account_info', label: '账号' },
                {
                  key: 'status',
                  label: '状态',
                  width: 'w-24',
                  render: (row) => statusBadge(String(row.status)),
                },
                { key: 'created_at', label: '时间' },
                {
                  key: 'remark',
                  label: '备注',
                  render: (row) => {
                    const w = row as unknown as Withdraw;
                    if (rejectID !== w.id) return w.remark === '' ? '—' : w.remark;
                    return (
                      <input
                        className="ctl h-7"
                        value={remark}
                        placeholder="拒绝原因"
                        autoFocus
                        onChange={(e) => setRemark(e.target.value)}
                      />
                    );
                  },
                },
              ]}
              actions={(row) => {
                const w = row as unknown as Withdraw;
                if (w.status === 'pending') {
                  if (rejectID === w.id) {
                    return (
                      <>
                        <button
                          type="button"
                          className="row-act row-act-danger"
                          disabled={busy}
                          onClick={() => void review(w, 'reject')}
                        >
                          确认
                        </button>
                        <button type="button" className="row-act" onClick={cancelReject}>
                          取消
                        </button>
                      </>
                    );
                  }
                  return (
                    <>
                      <button
                        type="button"
                        className="row-act"
                        disabled={busy}
                        onClick={() => void review(w, 'approve')}
                      >
                        通过
                      </button>
                      <button
                        type="button"
                        className="row-act row-act-danger"
                        disabled={busy}
                        onClick={() => startReject(w)}
                      >
                        拒绝
                      </button>
                    </>
                  );
                }
                if (w.status === 'approved') {
                  return (
                    <button
                      type="button"
                      className="row-act"
                      disabled={busy}
                      onClick={() => void review(w, 'pay')}
                    >
                      打款
                    </button>
                  );
                }
                return <span className="text-mini text-fg3">—</span>;
              }}
            />
          </div>

          <div className="pane-foot">
            <span className="text-xs text-fg3">共 {total} 条</span>
            <span className="flex-1" />
            <button
              type="button"
              className="btn btn-ghost h-7"
              disabled={page <= 1}
              onClick={() => setPage((p) => Math.max(1, p - 1))}
            >
              上一页
            </button>
            <button
              type="button"
              className="btn btn-ghost h-7"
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
      {notice ? <Toast text={notice} /> : null}
    </>
  );
}

function methodLabel(method: string) {
  if (method === 'alipay') return '支付宝';
  if (method === 'wechat' || method === 'wxpay') return '微信';
  return method === '' ? '—' : method;
}

function statusBadge(status: string) {
  if (status === 'pending') {
    return <span className="badge w-16 justify-center">待审</span>;
  }
  if (status === 'approved') {
    return <span className="badge badge-ok w-16 justify-center">已通过</span>;
  }
  if (status === 'paid') {
    return <span className="badge badge-ok w-16 justify-center">已打款</span>;
  }
  return <span className="badge badge-warn w-16 justify-center">已拒绝</span>;
}
