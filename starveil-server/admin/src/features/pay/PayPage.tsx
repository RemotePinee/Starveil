import { useCallback, useEffect, useState } from 'react';
import { DataTable } from '@/components/ui/DataTable';
import { PageSkeleton } from '@/components/ui/PageSkeleton';
import { Select } from '@/components/ui/Select';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { Toast } from '@/components/ui/Toast';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { copyText } from '@/lib/clipboard';

type PayConfig = {
  driver: string;
  url: string;
  pid: string;
  key?: string;
  type: string;
};

type Channel = {
  id: number;
  code: string;
  name: string;
  provider: string;
  driver: string;
  config: PayConfig;
  has_key: boolean;
  sort: number;
  status: string;
};

type Form = {
  id: number;
  code: string;
  name: string;
  driver: string;
  url: string;
  pid: string;
  key: string;
  type: string;
  sort: string;
  status: string;
};

const EMPTY: Form = {
  id: 0,
  code: '',
  name: '',
  driver: 'epay',
  url: '',
  pid: '',
  key: '',
  type: 'alipay',
  sort: '10',
  status: 'published',
};

const DRIVERS = [{ value: 'epay', label: '易支付（epay）' }];

const METHODS = [
  { value: 'alipay', label: '支付宝' },
  { value: 'wxpay', label: '微信支付' },
];

const STATUS_OPTIONS = [
  { value: 'published', label: '启用' },
  { value: 'offline', label: '停用' },
];

/** 标识会作为客户端 payment 参数传给后端，字符集与 service 层校验保持一致。 */
const CODE_RE = /^[a-z0-9_]+$/;

/** 支付通道：epay 驱动 + 网关参数维护，页面底部给出回调地址。 */
export function PayPage() {
  const [authed, setAuthed] = useState(true);
  const [rows, setRows] = useState<Channel[]>([]);
  const [form, setForm] = useState<Form>(EMPTY);
  const [delID, setDelID] = useState(0);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  /* 首屏加载态：rows 初始 [] 会先渲染成空表，数据回来再突然填满 */
  const [loading, setLoading] = useState(true);

  const load = useCallback(async () => {
    try {
      const res = await api.get<{ list: Channel[] }>('paychannels');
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

  const patch = (part: Partial<Form>) => setForm((prev) => ({ ...prev, ...part }));
  const editing = rows.find((r) => r.id === form.id);
  const callback = `${window.location.origin}/icciu_api.php/v1.Payment/notify`;

  function edit(ch: Channel) {
    setDelID(0);
    setError('');
    setNotice('');
    setForm({
      id: ch.id,
      code: ch.code,
      name: ch.name,
      driver: ch.driver || ch.provider || 'epay',
      url: ch.config.url,
      pid: ch.config.pid,
      key: '',
      type: ch.config.type || 'alipay',
      sort: String(ch.sort),
      status: ch.status,
    });
  }

  async function save() {
    setError('');
    setNotice('');
    const code = form.code.trim();
    if (!CODE_RE.test(code)) {
      setError('标识只允许小写字母、数字与下划线');
      return;
    }
    if (form.name.trim() === '') {
      setError('名称不能为空');
      return;
    }
    if (form.url.trim() !== '' && !/^https?:\/\//.test(form.url.trim())) {
      setError('网关地址需以 http:// 或 https:// 开头');
      return;
    }
    setBusy(true);
    try {
      const res = await api.post<{ id: number }>('paychannels', payloadOf(form, form.status));
      setNotice(form.id === 0 ? `已新增 #${res.id}` : '已保存');
      setForm(EMPTY);
      await load();
    } catch (err) {
      setError(errorText(err, '保存失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  // 启停走同一条保存接口：后端按 id != 0 走更新，所以要把整行的字段带回去
  async function toggle(ch: Channel) {
    setError('');
    setNotice('');
    try {
      const next = ch.status === 'published' ? 'offline' : 'published';
      await api.post('paychannels', rowPayload(ch, next));
      setNotice(next === 'published' ? `已启用 ${ch.name}` : `已停用 ${ch.name}`);
      await load();
    } catch (err) {
      setError(errorText(err, '状态更新失败，请重试'));
    }
  }

  // 删除两次点击：渠道一删，客户端下单会立刻失败，值得多一次确认
  async function remove(ch: Channel) {
    if (delID !== ch.id) {
      setDelID(ch.id);
      return;
    }
    setDelID(0);
    setError('');
    try {
      await api.del(`paychannels/${ch.id}`);
      setNotice(`已删除 ${ch.name}`);
      if (form.id === ch.id) setForm(EMPTY);
      await load();
    } catch (err) {
      setError(errorText(err, '删除失败，请重试'));
    }
  }

  async function copyCallback() {
    const ok = await copyText(callback);
    setNotice(ok ? '已复制回调地址' : '复制失败，请手动选择');
  }

  if (loading) return <PageSkeleton variant="table" rows={6} />;

  return (
    <>
      <div className="flex min-h-0 flex-1 flex-col gap-3">
        <div className="workbench with-side">
          <section className="pane">
            <div className="pane-head">
              <h2 className="text-sm font-semibold text-fg">支付通道</h2>
              <span className="badge">{rows.length}</span>
              {error ? <span className="text-xs text-tomato">{error}</span> : null}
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
                  { key: 'code', label: '标识', strong: true },
                  { key: 'name', label: '名称' },
                  {
                    key: 'driver',
                    label: '驱动',
                    width: 'w-24',
                    render: (row) => {
                      const ch = row as unknown as Channel;
                      return ch.driver || ch.provider || '—';
                    },
                  },
                  {
                    key: 'type',
                    label: '方式',
                    width: 'w-24',
                    render: (row) => methodLabel((row as unknown as Channel).config.type),
                  },
                  {
                    key: 'status',
                    label: '状态',
                    width: 'w-24',
                    render: (row) => statusBadge(String(row.status)),
                  },
                ]}
                actions={(row) => {
                  const ch = row as unknown as Channel;
                  return (
                    <>
                      <button type="button" className="row-act" onClick={() => edit(ch)}>
                        编辑
                      </button>
                      <button type="button" className="row-act" onClick={() => void toggle(ch)}>
                        {ch.status === 'published' ? '停用' : '启用'}
                      </button>
                      <button
                        type="button"
                        className="row-act row-act-danger"
                        onClick={() => void remove(ch)}
                      >
                        {delID === ch.id ? '确认' : '删除'}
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
                {form.id === 0 ? '新增通道' : `编辑 #${form.id}`}
              </h3>
              <span className="flex-1" />
              {form.id !== 0 ? (
                <button type="button" className="btn btn-ghost" onClick={() => setForm(EMPTY)}>
                  新建
                </button>
              ) : null}
            </div>
            <div className="pane-body">
              <div className="flex flex-col gap-3 p-4">
                <label className="flex flex-col gap-1.5" htmlFor="pay-code">
                  <span className="text-xs text-fg3">标识（小写字母 / 数字 / 下划线）</span>
                  <input
                    className="ctl" id="pay-code"
                    value={form.code}
                    placeholder="epay"
                    onChange={(e) => patch({ code: e.target.value })}
                  />
                </label>
                <label className="flex flex-col gap-1.5" htmlFor="pay-name">
                  <span className="text-xs text-fg3">名称</span>
                  <input
                    className="ctl" id="pay-name"
                    value={form.name}
                    placeholder="易支付"
                    onChange={(e) => patch({ name: e.target.value })}
                  />
                </label>
                <label className="flex flex-col gap-1.5" htmlFor="pay-driver">
                  <span className="text-xs text-fg3">驱动</span>
                  <Select
                    value={form.driver}
                    options={DRIVERS}
                    onChange={(v) => patch({ driver: v })}
                    ariaLabel="支付驱动" id="pay-driver"
                  />
                </label>
                <label className="flex flex-col gap-1.5" htmlFor="pay-url">
                  <span className="text-xs text-fg3">网关地址</span>
                  <input
                    className="ctl" id="pay-url"
                    value={form.url}
                    placeholder="https://pay.example.com/"
                    onChange={(e) => patch({ url: e.target.value })}
                  />
                </label>
                <label className="flex flex-col gap-1.5" htmlFor="pay-pid">
                  <span className="text-xs text-fg3">商户号 PID</span>
                  <input
                    className="ctl" id="pay-pid"
                    value={form.pid}
                    placeholder="1001"
                    onChange={(e) => patch({ pid: e.target.value })}
                  />
                </label>
                <label className="flex flex-col gap-1.5" htmlFor="pay-key">
                  <span className="text-xs text-fg3">商户密钥 KEY</span>
                  <input
                    className="ctl" id="pay-key"
                    type="password"
                    value={form.key}
                    placeholder={editing?.has_key ? '已保存，留空则沿用' : '易支付商户密钥'}
                    onChange={(e) => patch({ key: e.target.value })}
                  />
                </label>
                <label className="flex flex-col gap-1.5" htmlFor="pay-method">
                  <span className="text-xs text-fg3">支付方式</span>
                  <Select
                    value={form.type}
                    options={METHODS}
                    onChange={(v) => patch({ type: v })}
                    ariaLabel="支付方式" id="pay-method"
                  />
                </label>
                <div className="flex gap-3">
                  <label className="flex flex-1 flex-col gap-1.5" htmlFor="pay-sort">
                    <span className="text-xs text-fg3">排序</span>
                    <input
                      className="ctl" id="pay-sort"
                      inputMode="numeric"
                      value={form.sort}
                      onChange={(e) => patch({ sort: e.target.value })}
                    />
                  </label>
                  <label className="flex flex-1 flex-col gap-1.5" htmlFor="pay-status">
                    <span className="text-xs text-fg3">状态</span>
                    <Select
                      value={form.status}
                      options={STATUS_OPTIONS}
                      onChange={(v) => patch({ status: v })}
                      ariaLabel="通道状态" id="pay-status"
                    />
                  </label>
                </div>
                <p className="text-mini leading-relaxed text-fg3">
                  密钥只回显掩码；留空保存表示沿用库里已存的那一份，不会把密钥清空。
                </p>
              </div>
            </div>
            <div className="pane-foot">
              <span className="flex-1" />
              <button
                type="button"
                className="btn btn-primary"
                disabled={busy}
                onClick={() => void save()}
              >
                {busy ? '保存中…' : form.id === 0 ? '新增' : '保存'}
              </button>
            </div>
          </section>
        </div>

        <div className="flex shrink-0 items-center gap-3 rounded-tile bg-tile px-4 py-2.5">
          <span className="shrink-0 text-mini text-fg3">异步回调地址</span>
          <code className="min-w-0 flex-1 truncate font-mono text-xs text-fg2">
            {callback}
          </code>
          <button type="button" className="btn btn-ghost" onClick={() => void copyCallback()}>
            复制
          </button>
        </div>
      </div>
      {notice ? <Toast text={notice} /> : null}
    </>
  );
}

/** payloadOf 把表单变成后端的 PayChannelRow：config 里带全五项，密钥空串=沿用旧值。 */
function payloadOf(f: Form, status: string) {
  return {
    id: f.id,
    code: f.code.trim(),
    name: f.name.trim(),
    provider: f.driver,
    driver: f.driver,
    config: {
      driver: f.driver,
      url: f.url.trim(),
      pid: f.pid.trim(),
      key: f.key.trim(),
      type: f.type,
    },
    sort: Number(f.sort) || 0,
    status,
  };
}

/** rowPayload 用于启停：接口按整行保存，所以把已有值原样带回，密钥留空即保留。 */
function rowPayload(ch: Channel, status: string) {
  return {
    id: ch.id,
    code: ch.code,
    name: ch.name,
    provider: ch.provider || ch.driver,
    driver: ch.driver || 'epay',
    config: {
      driver: ch.driver || 'epay',
      url: ch.config.url,
      pid: ch.config.pid,
      key: '',
      type: ch.config.type || 'alipay',
    },
    sort: ch.sort,
    status,
  };
}

function methodLabel(type: string) {
  if (type === 'wxpay') return '微信支付';
  if (type === 'alipay') return '支付宝';
  return '—';
}

function statusBadge(status: string) {
  return status === 'published' ? (
    <span className="badge badge-ok w-16 justify-center">启用</span>
  ) : (
    <span className="badge badge-warn w-16 justify-center">停用</span>
  );
}
