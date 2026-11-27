import { useEffect, useRef, useState } from 'react';
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { DataTable } from '@/components/ui/DataTable';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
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
const EMPTY_WITHDRAWS: Withdraw[] = [];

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

/**
 * 拒绝原因输入框：行内点「拒绝」后出现即聚焦，运营不用再点一次。
 *
 * 原来用 autoFocus 属性，被 jsx-a11y/no-autofocus 拦（会在读屏软件开始朗读前抢焦点）；
 * 换成挂载后主动 focus，行为一致而规则合规。
 */
function RemarkInput({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const ref = useRef<HTMLInputElement>(null);
  useEffect(() => {
    ref.current?.focus();
  }, []);
  return (
    <input
      ref={ref}
      className="ctl h-7"
      value={value}
      placeholder="拒绝原因"
      onChange={(e) => onChange(e.target.value)}
    />
  );
}
export function WithdrawPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [status, setStatus] = useState('all');
  const [page, setPage] = useState(1);
  const [rejectID, setRejectID] = useState(0);
  const [remark, setRemark] = useState('');
  // 「通过」是两步操作：先选中待放款的那笔，确认栏里核对金额/账号/申请时间后才真放款
  const [approveID, setApproveID] = useState(0);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);

  const query = useQuery({
    queryKey: ['withdraws', page, status],
    queryFn: () => {
      const filter = status === 'all' ? '' : `&status=${status}`;
      return api.get<{ list: Withdraw[]; total: number }>(`withdraws?page=${page}&limit=${LIMIT}${filter}`);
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
    else setError(errorText(query.error, '加载失败，请重试'));
  }, [query.error]);

  useAuthGuard(authed);

  const rows = query.data?.list ?? EMPTY_WITHDRAWS;
  const total = query.data?.total ?? 0;
  const load = () => queryClient.invalidateQueries({ queryKey: ['withdraws'] });

  const pageCount = Math.max(1, Math.ceil(total / LIMIT));
  const approveTarget = rows.find((r) => r.id === approveID);

  function choose(next: string) {
    setStatus(next);
    setPage(1);
    setRejectID(0);
    setRemark('');
    setApproveID(0);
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

  function startApprove(w: Withdraw) {
    setApproveID(w.id);
    setRejectID(0);
    setRemark('');
    setError('');
    setNotice('');
  }

  function cancelApprove() {
    setApproveID(0);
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
      cancelApprove();
      await load();
    } catch (err) {
      setError(errorText(err, '审核失败，请重试'));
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
            {approveTarget ? (
              <div className="flex w-full flex-wrap items-center gap-2 rounded-control bg-tile2 px-3 py-2 text-mini">
                <b className="text-fg">确认通过并放款</b>
                <span className="font-mono font-semibold text-fg">
                  ¥{Number(approveTarget.amount).toFixed(2)}
                </span>
                <span className="text-fg2">
                  {methodLabel(approveTarget.method)} · {approveTarget.realname} ·{' '}
                  {approveTarget.account_info}
                </span>
                <span className="text-fg3">申请于 {approveTarget.created_at}</span>
                <span className="flex-1" />
                <button
                  type="button"
                  className="btn btn-primary btn-sm"
                  disabled={busy}
                  onClick={() => void review(approveTarget, 'approve')}
                >
                  确认放款
                </button>
                <button type="button" className="btn btn-ghost btn-sm" onClick={cancelApprove}>
                  取消
                </button>
              </div>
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
                    return <RemarkInput value={remark} onChange={setRemark} />;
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
                        onClick={() => startApprove(w)}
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
