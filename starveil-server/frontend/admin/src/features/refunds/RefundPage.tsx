import { useEffect, useState } from 'react';
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { DataTable } from '@/components/ui/DataTable';
import { Select } from '@/components/ui/Select';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { yuanText } from '@/features/pay/money';
import { REFUND_COLUMNS } from './refund-columns';
import {
  REFUND_STATUS_OPTIONS,
  canConfirmRefund,
  canReopenRefund,
  refundConfirmErrorText,
  refundRequestErrorText,
  validateRefundForm,
  type RefundRow,
} from './refund-utils';

/** 与提现页一致：后端 limit 超过 100 会被重置，20 是后台统一的每页条数。 */
const LIMIT = 20;
const EMPTY_REFUNDS: RefundRow[] = [];

/**
 * 退款管理：发起退款 → 平台自动退 / 人工退 → 确认到账并回退权益。
 *
 * 后台只做「发起」「重新发起」和「确认」三件事，中间那一步必须人去商户后台完成——
 * 平台没有线上退款接口时，客户端能做的只有记住退款单号，等人回来确认。
 * 平台拒绝过的单（failed）可以重新发起：后端复用同一行、换新单号，不会再建一笔。
 */
export function RefundPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [status, setStatus] = useState('');
  const [page, setPage] = useState(1);
  const [orderNo, setOrderNo] = useState('');
  const [reason, setReason] = useState('');
  /*
   * 确认要按两下：确认之后会员时长立刻回退，而钱早已在平台侧退走，
   * 点错没有撤销入口（后端也刻意不做反向接口）。
   */
  const [confirmNo, setConfirmNo] = useState('');
  /*
   * 确认时填的平台流水号。
   *
   * requested 的单必须带（后端强制）：它是"我去商户后台核对过这笔流水"的凭据。
   * processing 的单可留空，但填上能让对账少查一次平台后台。
   */
  const [tradeNo, setTradeNo] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  // 错误走右下角浮层：留在页面里会顶动表格布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);

  const query = useQuery({
    queryKey: ['refunds', page, status],
    queryFn: () => {
      const q = new URLSearchParams({ page: String(page), limit: String(LIMIT) });
      // status 为空表示「全部」：参数干脆不发，后端不筛
      if (status !== '') q.set('status', status);
      return api.get<{ list: RefundRow[]; total: number }>(`refunds?${q.toString()}`);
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
    else setError(errorText(query.error, '退款列表加载失败，请重试'));
  }, [query.error]);

  useAuthGuard(authed);

  const rows = query.data?.list ?? EMPTY_REFUNDS;
  const total = query.data?.total ?? 0;
  const load = () => queryClient.invalidateQueries({ queryKey: ['refunds'] });

  const pageCount = Math.max(1, Math.ceil(total / LIMIT));
  // 正在等待确认的那一行：行内按钮只负责选中，真正的确认在下方确认栏里。
  const confirmRow = rows.find((r) => r.refund_no === confirmNo) ?? null;

  async function submit() {
    const invalid = validateRefundForm(orderNo, reason);
    if (invalid !== '') {
      setError(invalid);
      return;
    }
    setBusy(true);
    setError('');
    try {
      const res = await api.post<{ refund_no: string; status: string }>('refunds/request', {
        order_no: orderNo.trim(),
        reason: reason.trim(),
      });
      /*
       * status=processing 不是失败：平台不支持线上退款，钱要在商户后台手动退。
       * 这时必须把退款单号喊出来——运营退完钱回来，要靠它找到该确认哪一单。
       */
      if (res.status === 'processing') {
        toast.warn(`已登记退款单 ${res.refund_no}：请到商户后台完成退款，再回来点「确认已退款」`);
      } else {
        toast.success(`退款成功，退款单号 ${res.refund_no}`);
      }
      setOrderNo('');
      setReason('');
      if (page !== 1) setPage(1);
      await load();
    } catch (err) {
      setError(refundRequestErrorText(err));
    } finally {
      setBusy(false);
    }
  }

  /*
   * 选中一行等待确认（再点一下是取消）。
   *
   * 第一下只选中、不提交：确认要同时决定"平台流水号"，而这一步之后会员时长
   * 立刻回退、没有撤销入口（后端也刻意不做反向接口）。
   */
  function armConfirm(refundNo: string) {
    setConfirmNo(confirmNo === refundNo ? '' : refundNo);
    setTradeNo('');
  }

  async function confirmRefund(row: RefundRow) {
    // requested 的单后端强制要流水号：先在这里挡住，省一次必然失败的往返。
    if (row.status === 'requested' && tradeNo.trim() === '') {
      setError('平台已受理、本地未落账：请先在商户后台核对流水，填上平台流水号再确认');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const res = await api.post<{ refund_no: string; status: string; revoked_days: number }>(
        'refunds/confirm',
        { refund_no: row.refund_no, platform_trade_no: tradeNo.trim() },
      );
      // revoked_days 是「回退了多少天会员」：客服要对得上用户被收走的那段时长
      toast.success(
        res.revoked_days > 0
          ? `已确认退款 ${res.refund_no}，回退 ${res.revoked_days} 天会员`
          : `已确认退款 ${res.refund_no}`,
      );
      // 只有成功才收起确认栏：失败时把流水号留着，运营改一个字就能重试
      setConfirmNo('');
      setTradeNo('');
      await load();
    } catch (err) {
      setError(refundConfirmErrorText(err));
    } finally {
      setBusy(false);
    }
  }

  /**
   * 重新发起一笔失败过的退款。
   *
   * 原因沿用该行：重开的语义是「上一次没退成，再试一次」，退款理由没变；
   * 只有历史数据里原因为空时，才退回到上方表单填的那句。
   * 成功后必须把**新**单号喊出来——后端会换 refund_no，拿旧单号去商户后台是对不上的。
   */
  async function reopenRefund(row: RefundRow) {
    const why = row.reason.trim() !== '' ? row.reason.trim() : reason.trim();
    if (why === '') {
      setError('该退款单没有原因，请在上方「退款原因」里填写后再重新发起');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const res = await api.post<{ refund_no: string; status: string }>('refunds/request', {
        order_no: row.order_no,
        reason: why,
      });
      if (res.status === 'processing') {
        toast.warn(
          `已重新发起退款单 ${res.refund_no}：请到商户后台完成退款，再回来点「确认已退款」`,
        );
      } else {
        toast.success(`已重新发起退款，新退款单号 ${res.refund_no}`);
      }
      await load();
    } catch (err) {
      setError(refundRequestErrorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="workbench">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">退款管理</h2>
          <span className="badge">{total}</span>
          <span className="flex-1" />
          <button type="button" className="btn btn-ghost" onClick={() => void load()}>
            刷新
          </button>
        </div>

        <div className="flex flex-wrap items-end gap-2 border-b border-line/40 px-4 py-3">
          <label className="flex w-56 flex-col gap-1.5" htmlFor="refund-order">
            <span className="text-xs text-fg3">订单号</span>
            <input
              id="refund-order"
              className="ctl"
              value={orderNo}
              placeholder="要退款的订单号"
              onChange={(e) => setOrderNo(e.target.value)}
            />
          </label>
          <label className="flex min-w-64 flex-1 flex-col gap-1.5" htmlFor="refund-reason">
            <span className="text-xs text-fg3">退款原因</span>
            <input
              id="refund-reason"
              className="ctl"
              value={reason}
              placeholder="如：用户投诉未开通，客服核实后全额退款"
              onChange={(e) => setReason(e.target.value)}
            />
          </label>
          <button
            type="button"
            className="btn btn-primary"
            disabled={busy}
            onClick={() => void submit()}
          >
            {busy ? '提交中…' : '发起退款'}
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-2 px-4 py-2">
          <span className="text-xs text-fg3">状态</span>
          <Select
            id="refund-status"
            ariaLabel="按状态筛选退款单"
            className="w-32"
            compact
            value={status}
            options={REFUND_STATUS_OPTIONS}
            onChange={(v) => {
              setStatus(v);
              setPage(1);
              setConfirmNo('');
            }}
          />
          <span className="flex-1" />
          <span className="text-mini text-fg3">
            失败的单可以重新发起；待确认的需先在商户后台退完再回来确认
          </span>
        </div>

        {confirmRow ? (
          /*
           * 确认栏：行内按钮只负责选中，真正的确认在这里。
           * 平台流水号必须单独给一个输入框——停在 requested 的单没有它确认不了，
           * 而操作列只有 240px，塞不下"输入框 + 两颗按钮"。
           */
          <div className="flex flex-wrap items-center gap-2 border-b border-line/40 bg-tile2/40 px-4 py-2">
            <span className="text-xs text-fg3">
              确认退款单 <span className="text-fg">{confirmRow.refund_no}</span>（
              {yuanText(confirmRow.amount_cents)}）
            </span>
            {confirmRow.status === 'requested' ? (
              <span className="text-mini text-fg3">
                平台已受理、本地未落账：核对平台流水后点确认（流水号必填）
              </span>
            ) : null}
            <input
              className="ctl w-64"
              value={tradeNo}
              placeholder="平台流水号（商户后台核对后填写，建议填）"
              aria-label="平台流水号"
              onChange={(e) => setTradeNo(e.target.value)}
            />
            <button
              type="button"
              className="btn btn-primary btn-sm"
              disabled={busy}
              onClick={() => void confirmRefund(confirmRow)}
            >
              {busy ? '确认中…' : '确认退款'}
            </button>
            <button type="button" className="btn btn-ghost btn-sm" onClick={() => setConfirmNo('')}>
              取消
            </button>
          </div>
        ) : null}

        <div className="pane-body">
          <DataTable
            idKey="id"
            rows={rows}
            columns={REFUND_COLUMNS}
            empty="暂无退款单"
            actions={(row) => {
              // 失败的行给「重新发起」，可确认的行（requested / processing）给
              // 「确认已退款」：两者互斥，一行的状态只可能是其中一个，
              // 同时摆两颗按钮只会点错。
              if (canReopenRefund(row.status)) {
                return (
                  <button
                    type="button"
                    className="row-act"
                    disabled={busy}
                    // 新单会换号，旧单号留在 title 里供对账时回查
                    title={`上次退款单号 ${row.refund_no}`}
                    onClick={() => void reopenRefund(row)}
                  >
                    重新发起
                  </button>
                );
              }
              if (!canConfirmRefund(row.status)) {
                return <span className="text-mini text-fg3">—</span>;
              }
              const armed = confirmNo === row.refund_no;
              return (
                <button
                  type="button"
                  className={armed ? 'row-act row-act-danger' : 'row-act'}
                  disabled={busy}
                  // 单号列只放订单号，退款单号靠 title 给：要跟商户后台的对账单核
                  title={`退款单号 ${row.refund_no}`}
                  onClick={() => armConfirm(row.refund_no)}
                >
                  {armed ? '取消' : '确认已退款'}
                </button>
              );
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
  );
}
