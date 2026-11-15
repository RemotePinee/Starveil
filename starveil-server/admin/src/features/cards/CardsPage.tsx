import { useCallback, useEffect, useState } from 'react';
import { LoginPage } from '@/features/auth/LoginPage';
import { DataTable } from '@/components/ui/DataTable';
import { ApiError, AuthError, api } from '@/lib/api';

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
  created_at: string;
};

const KINDS = [
  { value: 'points', label: '积分卡' },
  { value: 'vip', label: '会员天数' },
  { value: 'money', label: '充值金额' },
];

/** 卡密：批量生成 + 列表 + 停售/删除。 */
export function CardsPage() {
  const [authed, setAuthed] = useState(true);
  const [rows, setRows] = useState<Card[]>([]);
  const [count, setCount] = useState('10');
  const [kind, setKind] = useState('points');
  const [value, setValue] = useState('100');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const res = await api.get<{ list: Card[] }>('cards?limit=100');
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

  async function generate() {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      const n = Number(value) || 0;
      await api.post('cards', {
        count: Number(count) || 10,
        card_type: kind,
        card_value: kind === 'vip' ? n : 0,
        card_points: kind === 'points' ? n : 0,
        card_money: kind === 'money' ? n : 0,
      });
      setNotice('已生成');
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '生成失败');
    } finally {
      setBusy(false);
    }
  }

  async function toggle(card: Card) {
    await api.post('cards/status', { id: card.id, sale_status: card.sale_status === 1 ? 0 : 1 });
    await load();
  }

  async function remove(id: number) {
    try {
      await api.del(`cards/${id}`);
      await load();
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '删除失败');
    }
  }

  if (!authed) return <LoginPage onSuccess={() => void load()} reason="会话已失效，请重新登录" />;

  return (
    <div className="workbench with-side">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">卡密</h2>
          <span className="badge">{rows.length}</span>
          {error ? <span className="text-xs text-tomato">{error}</span> : null}
          {notice ? <span className="text-xs text-lime">{notice}</span> : null}
          <span className="flex-1" />
          <button type="button" className="btn btn-ghost" onClick={() => void load()}>
            刷新
          </button>
          <a className="btn btn-ghost" href="/admin/api/cards/export" download>
            导出
          </a>
        </div>
        <div className="pane-body">
          <DataTable
            idKey="id"
            rows={rows as unknown as Record<string, unknown>[]}
            columns={[
              { key: 'card_no', label: '卡号', strong: true },
              { key: 'card_pwd', label: '密码' },
              { key: 'card_type', label: '类型' },
              { key: 'card_points', label: '积分', numeric: true },
              { key: 'card_money', label: '金额', numeric: true },
              { key: 'status', label: '状态' },
            ]}
            actions={(row) => {
              const card = row as unknown as Card;
              return (
                <>
                  <button
                    type="button"
                    className="rounded-chip px-2 py-1 text-xs text-fg2 hover:bg-tile2"
                    onClick={() => void toggle(card)}
                  >
                    {card.sale_status === 1 ? '停售' : '启用'}
                  </button>
                  <button
                    type="button"
                    className="btn-danger ml-1 rounded-chip px-2 py-1 text-xs"
                    onClick={() => void remove(card.id)}
                  >
                    删除
                  </button>
                </>
              );
            }}
          />
        </div>
      </section>

      <section className="pane">
        <div className="pane-head">
          <h3 className="text-sm font-semibold text-fg">生成卡密</h3>
        </div>
        <div className="pane-body">
          <div className="flex flex-col gap-3 p-4">
            <label className="flex flex-col gap-1.5">
              <span className="text-xs text-fg3">数量</span>
              <input className="ctl" inputMode="numeric" value={count} onChange={(e) => setCount(e.target.value)} />
            </label>
            <label className="flex flex-col gap-1.5">
              <span className="text-xs text-fg3">类型</span>
              <select className="ctl" value={kind} onChange={(e) => setKind(e.target.value)}>
                {KINDS.map((k) => (
                  <option key={k.value} value={k.value}>
                    {k.label}
                  </option>
                ))}
              </select>
            </label>
            <label className="flex flex-col gap-1.5">
              <span className="text-xs text-fg3">
                {kind === 'vip' ? '天数' : kind === 'money' ? '金额（元）' : '积分'}
              </span>
              <input className="ctl" inputMode="numeric" value={value} onChange={(e) => setValue(e.target.value)} />
            </label>
          </div>
        </div>
        <div className="pane-foot">
          <span className="flex-1" />
          <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void generate()}>
            {busy ? '生成中…' : '生成'}
          </button>
        </div>
      </section>
    </div>
  );
}
