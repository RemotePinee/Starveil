import { useCallback, useEffect, useMemo, useState } from 'react';
import { useToast } from '@/components/ui/Toast';
import { DataTable } from '@/components/ui/DataTable';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { Select } from '@/components/ui/Select';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { copyText } from '@/lib/clipboard';

type Card = {
  id: number;
  card_no: string;
  card_pwd: string;
  card_type: string;
  card_value: number;
  card_money: number;
  card_points: number;
  status: string;
  sale_status: number;
  used_by: number;
  created_at: string;
};

/**
 * 生成表单只给两种卡面。金币在库里仍写 card_type=points：
 * 兑换端（repo/mysql/commerce.go）只认 vip / points，写 gold 会被当成会员卡天数。
 */
const KINDS = [
  { value: 'vip', label: '会员天数' },
  { value: 'gold', label: '金币' },
];

const TYPE_LABEL: Record<string, string> = {
  vip: '会员天数',
  points: '金币',
  money: '充值金额',
};

const FILTERS = [
  { key: 'all', label: '全部' },
  { key: 'unused', label: '未使用' },
  { key: 'used', label: '已使用' },
  { key: 'disabled', label: '已作废' },
];

/** 卡密：批量生成 + 状态统计 + 列表（复制 / 作废）+ CSV 导出。 */
export function CardsPage() {
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  const [rows, setRows] = useState<Card[]>([]);
  const [filter, setFilter] = useState('all');
  const [count, setCount] = useState('10');
  const [kind, setKind] = useState('vip');
  const [face, setFace] = useState('30');
  const [voidID, setVoidID] = useState(0);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);
  /*
   * 首屏加载态。手工取数的页面没有 react-query 的 isPending，
   * 不自己立一个的话，rows 初始值 [] 会先渲染成一张空表（看起来像"数据没了"），
   * 数据回来再突然填满。finally 里落地——失败分支也要落，否则永远停在骨架上。
   */
  const [, setLoading] = useState(true);

  const load = useCallback(async () => {
    try {
      const res = await api.get<{ list: Card[] }>('cards?limit=200');
      setRows(res.list ?? []);
      setAuthed(true);
      setError('');
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(errorText(err, '加载失败，请重试'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load]);

  useAuthGuard(authed);

  const counts = useMemo(() => {
    const base: Record<string, number> = { all: rows.length, unused: 0, used: 0, disabled: 0 };
    for (const c of rows) base[c.status] = (base[c.status] ?? 0) + 1;
    return base;
  }, [rows]);

  const shown = useMemo(
    () => (filter === 'all' ? rows : rows.filter((c) => c.status === filter)),
    [rows, filter],
  );

  async function generate() {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const n = Number(count);
      const value = Math.floor(Number(face));
      if (!Number.isInteger(n) || n < 1 || n > 200) {
        setError('数量需为 1-200 的整数');
        return;
      }
      if (!Number.isInteger(value) || value <= 0) {
        setError('面值需为大于 0 的整数');
        return;
      }
      await api.post('cards', {
        count: n,
        card_type: kind === 'vip' ? 'vip' : 'points',
        card_value: value,
        card_points: kind === 'vip' ? 0 : value,
        card_money: 0,
      });
      setNotice(`已生成 ${n} 张${kind === 'vip' ? '会员天数卡' : '金币卡'}`);
      await load();
    } catch (err) {
      setError(errorText(err, '生成失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  // 作废两次点击：第一次只把按钮切换成"确认"，避免误点把卡号报废
  async function voidCard(card: Card) {
    if (voidID !== card.id) {
      setVoidID(card.id);
      setNotice('');
      return;
    }
    setVoidID(0);
    try {
      await api.post('cards/void', { id: card.id });
      setNotice(`已作废 ${card.card_no}`);
      await load();
    } catch (err) {
      setError(errorText(err, '作废失败，请重试'));
    }
  }

  async function copyNo(card: Card) {
    const ok = await copyText(card.card_no);
    setNotice(ok ? `已复制卡号 ${card.card_no}` : '复制失败，请手动选择卡号');
  }

  async function copyPwd(card: Card) {
    const ok = await copyText(card.card_pwd);
    setNotice(ok ? `已复制卡密 ${card.card_pwd}` : '复制失败，请手动选择卡密');
  }

  /* 首屏：铺表格骨架，别先渲染一张空表再被数据填满 */

  return (
    <>
      <div className="workbench with-side">
        <section className="pane">
          <div className="pane-head">
            <h2 className="text-sm font-semibold text-fg">卡密</h2>
            <span className="badge">{rows.length}</span>
            <span className="flex-1" />
            <button type="button" className="btn btn-ghost" onClick={() => void load()}>
              刷新
            </button>
            <a className="btn btn-ghost" href="/admin/api/cards/export" download>
              导出 CSV
            </a>
          </div>

          <div className="flex flex-wrap items-center gap-2 px-4 py-2">
            {FILTERS.map((f) => {
              const active = filter === f.key;
              return (
                <button
                  key={f.key}
                  type="button"
                  className={[
                    'flex items-baseline gap-1.5 rounded-chip px-2.5 py-1 text-mini transition-colors',
                    active ? 'bg-tile2 text-fg' : 'text-fg3 hover:bg-tile2 hover:text-fg2',
                  ].join(' ')}
                  onClick={() => setFilter(f.key)}
                >
                  <span className="text-sm font-semibold tabular-nums">{counts[f.key] ?? 0}</span>
                  <span>{f.label}</span>
                </button>
              );
            })}
          </div>

          <div className="pane-body">
            <DataTable
              idKey="id"
              rows={shown as unknown as Record<string, unknown>[]}
              columns={[
                { key: 'card_no', label: '卡号', strong: true },
                { key: 'card_pwd', label: '卡密' },
                {
                  key: 'card_type',
                  label: '类型',
                  width: 'w-24',
                  render: (row) => TYPE_LABEL[String(row.card_type)] ?? String(row.card_type),
                },
                {
                  key: 'card_value',
                  label: '面值',
                  numeric: true,
                  width: 'w-20',
                  render: (row) =>
                    String(row.card_type) === 'vip'
                      ? `${String(row.card_value)} 天`
                      : String(row.card_value),
                },
                {
                  key: 'status',
                  label: '状态',
                  width: 'w-24',
                  render: (row) => statusBadge(String(row.status)),
                },
                {
                  key: 'used_by',
                  label: '使用人',
                  width: 'w-20',
                  render: (row) => (Number(row.used_by) > 0 ? `#${String(row.used_by)}` : '—'),
                },
                { key: 'created_at', label: '创建时间' },
              ]}
              actions={(row) => {
                const card = row as unknown as Card;
                const unused = card.status === 'unused';
                return (
                  <>
                    <button type="button" className="row-act" onClick={() => void copyNo(card)}>
                      复制卡号
                    </button>
                    <button type="button" className="row-act ml-1" onClick={() => void copyPwd(card)}>
                      复制卡密
                    </button>
                    {unused ? (
                      <button
                        type="button"
                        className="row-act row-act-danger ml-1"
                        onClick={() => void voidCard(card)}
                      >
                        {voidID === card.id ? '确认' : '作废'}
                      </button>
                    ) : null}
                  </>
                );
              }}
            />
          </div>
        </section>

        <SplitHandle target="side" />

        <section className="pane">
          <div className="pane-head">
            <h3 className="text-sm font-semibold text-fg">生成卡密</h3>
            <span className="flex-1" />
            <span className="text-mini text-fg3">单次 1-200 张</span>
          </div>
          <div className="pane-body">
            <div className="flex flex-col gap-3 p-4">
              <label className="flex flex-col gap-1.5" htmlFor="cards-count">
                <span className="text-xs text-fg3">数量</span>
                <input
                  className="ctl" id="cards-count"
                  inputMode="numeric"
                  value={count}
                  onChange={(e) => setCount(e.target.value)}
                />
              </label>
              <label className="flex flex-col gap-1.5" htmlFor="cards-kind">
                <span className="text-xs text-fg3">类型</span>
                <Select
                  value={kind}
                  options={KINDS}
                  onChange={setKind}
                  ariaLabel="卡密类型" id="cards-kind"
                />
              </label>
              <label className="flex flex-col gap-1.5">
                <span className="text-xs text-fg3">
                  {kind === 'vip' ? '会员天数' : '金币数量'}
                </span>
                <input
                  className="ctl"
                  inputMode="numeric"
                  value={face}
                  onChange={(e) => setFace(e.target.value)}
                />
              </label>
              <p className="text-mini leading-relaxed text-fg3">
                面值必须大于 0，生成后不可修改；卡号与口令由服务端随机分配。
              </p>
            </div>
          </div>
          <div className="pane-foot">
            <span className="flex-1" />
            <button
              type="button"
              className="btn btn-primary"
              disabled={busy}
              onClick={() => void generate()}
            >
              {busy ? '生成中…' : '生成'}
            </button>
          </div>
        </section>
      </div>
    </>
  );
}

/** statusBadge 用固定宽度，状态文案长短不同也不会把列挤动。 */
function statusBadge(status: string) {
  if (status === 'unused') {
    return <span className="badge badge-ok w-16 justify-center">未使用</span>;
  }
  if (status === 'disabled') {
    return <span className="badge badge-warn w-16 justify-center">已作废</span>;
  }
  return <span className="badge w-16 justify-center">已使用</span>;
}
