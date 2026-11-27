import { useEffect, useRef, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { DataTable } from '@/components/ui/DataTable';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { copyText } from '@/lib/clipboard';
import { PayChannelForm } from './PayChannelForm';
import { EMPTY, type Form } from './pay-form';

const EMPTY_CHANNELS: Channel[] = [];
const EMPTY_NOTIFY: PayNotify = {
  enabled: false,
  base: '',
  detected: '',
  source: 'auto',
  notify_url: '',
  return_url: '',
};

type PayConfig = {
  driver: string;
  url: string;
  pid: string;
  key?: string;
  type: string;
};

/** 服务端下发的易支付回调/跳转地址（来自 EPAY_NOTIFY_URL / EPAY_RETURN_URL）。 */
type PayNotify = {
  /** 网关参数（EPAY_PID/KEY/API）是否齐全；没配时回调地址只是占位。 */
  enabled: boolean;
  /** 运营手填的基地址（只到域名）；空表示跟随部署地址。 */
  base: string;
  /** 本次请求识别到的部署地址，用于占位提示与"自动"说明。 */
  detected: string;
  /** setting = 后台手动纠正，auto = 按当前访问域名自动识别。 */
  source: 'setting' | 'auto';
  notify_url: string;
  return_url: string;
};

type Channel = {
  id: number;
  code: string;
  name: string;
  /** 渠道图标 URL（图库/外链）；空表示客户端用内置图标。 */
  icon: string;
  provider: string;
  driver: string;
  config: PayConfig;
  has_key: boolean;
  sort: number;
  status: string;
};

/** 标识会作为客户端 payment 参数传给后端，字符集与 service 层校验保持一致。 */
const CODE_RE = /^[a-z0-9_]+$/;

/** 支付通道：epay 驱动 + 网关参数维护，页面底部给出回调地址。 */
export function PayPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [form, setForm] = useState<Form>(EMPTY);
  const [baseDraft, setBaseDraft] = useState('');
  const [editingNotify, setEditingNotify] = useState(false);
  const notifyInput = useRef<HTMLInputElement>(null);
  const [notifyBusy, setNotifyBusy] = useState(false);
  const [delID, setDelID] = useState(0);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);

  const channelsQuery = useQuery({
    queryKey: ['paychannels'],
    queryFn: async () => (await api.get<{ list: Channel[] }>('paychannels')).list ?? EMPTY_CHANNELS,
  });

  const notifyQuery = useQuery({
    queryKey: ['paynotify'],
    queryFn: () => api.get<PayNotify>('paynotify', undefined, { silent: true }),
    retry: false,
    meta: { silent: true },
  });

  useEffect(() => {
    if (channelsQuery.isSuccess) {
      setAuthed(true);
      setError('');
    }
  }, [channelsQuery.isSuccess]);

  useEffect(() => {
    if (!channelsQuery.error) return;
    if (channelsQuery.error instanceof AuthError) setAuthed(false);
    else setError(errorText(channelsQuery.error, '加载失败，请重试'));
  }, [channelsQuery.error]);

  useAuthGuard(authed);

  const rows = channelsQuery.data ?? EMPTY_CHANNELS;
  const notify = notifyQuery.data ?? EMPTY_NOTIFY;
  const load = () => queryClient.invalidateQueries({ queryKey: ['paychannels'] });

  const patch = (part: Partial<Form>) => setForm((prev) => ({ ...prev, ...part }));
  const editing = rows.find((r) => r.id === form.id);
  /*
   * 回调地址只认服务端配置。用 window.location.origin 拼是错的：
   * 后台可能开在 vite 5173 或局域网某台机器上，网关打不到那个地址。
   */
  const callback = notify.notify_url;

  function edit(ch: Channel) {
    setDelID(0);
    setError('');
    setNotice('');
    setForm({
      id: ch.id,
      code: ch.code,
      name: ch.name,
      icon: ch.icon ?? '',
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

  /*
   * 回调地址是运行期配置：换域名、切生产都在这改，不用登服务器改 .env。
   * 展示的永远是拼好的完整地址（路径由服务端固定），编辑时改的是主机部分；
   * 服务端会把完整地址归一化成基地址存下来。
   */
  const notifyDirty = editingNotify && baseDraft.trim() !== callback.trim();

  // 进编辑态直接把光标放进输入框（表单一行只有一个可编辑项，省一次点击）
  useEffect(() => {
    if (editingNotify) notifyInput.current?.focus();
  }, [editingNotify]);

  function startEditNotify() {
    setBaseDraft(callback);
    setEditingNotify(true);
  }

  async function saveNotifyBase() {
    setNotifyBusy(true);
    setError('');
    setNotice('');
    try {
      const res = await api.post<PayNotify>('paynotify', { base: baseDraft.trim() });
      queryClient.setQueryData(['paynotify'], res);
      setEditingNotify(false);
      setNotice('回调地址已保存');
    } catch (err) {
      setError(errorText(err, '保存回调地址失败'));
    } finally {
      setNotifyBusy(false);
    }
  }

  async function copyCallback() {
    const ok = await copyText(callback);
    setNotice(ok ? '已复制回调地址' : '复制失败，请手动选择');
  }


  return (
    <>
      <div className="flex min-h-0 flex-1 flex-col gap-3">
        <div className="workbench with-side">
          <section className="pane">
            <div className="pane-head">
              <h2 className="text-sm font-semibold text-fg">支付通道</h2>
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
                    <div className="flex items-center justify-end gap-1.5">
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
                    </div>
                  );
                }}
              />
            </div>
          </section>

          <SplitHandle target="side" />

          <PayChannelForm
            form={form}
            hasSavedKey={editing?.has_key === true}
            busy={busy}
            patch={patch}
            onReset={() => setForm(EMPTY)}
            onSave={() => void save()}
          />
        </div>

        <div className="flex shrink-0 items-center gap-3 rounded-tile bg-tile px-4 py-2.5">
          <span className="shrink-0 text-mini text-fg3">异步回调地址</span>
          {editingNotify ? (
            <input
              className="ctl min-w-0 flex-1"
              ref={notifyInput}
              value={baseDraft}
              aria-label="异步回调地址"
              onChange={(e) => setBaseDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === 'Enter' && notifyDirty) void saveNotifyBase();
                if (e.key === 'Escape') setEditingNotify(false);
              }}
            />
          ) : (
            <code className="min-w-0 flex-1 truncate font-mono text-xs text-fg2">{callback}</code>
          )}
          {editingNotify ? null : (
            <button
              type="button"
              className="btn btn-ghost"
              disabled={!callback}
              onClick={() => void copyCallback()}
            >
              复制
            </button>
          )}
          <button
            type="button"
            className={notifyDirty ? 'btn btn-primary' : 'btn btn-ghost'}
            disabled={notifyBusy || (editingNotify && !notifyDirty)}
            onClick={() => (editingNotify ? void saveNotifyBase() : startEditNotify())}
          >
            {notifyBusy ? '保存中…' : notifyDirty ? '保存' : '编辑'}
          </button>
        </div>
      </div>
    </>
  );
}

/** payloadOf 把表单变成后端的 PayChannelRow：config 里带全五项，密钥空串=沿用旧值。 */
function payloadOf(f: Form, status: string) {
  return {
    id: f.id,
    code: f.code.trim(),
    name: f.name.trim(),
    icon: f.icon.trim(),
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
    icon: ch.icon ?? '',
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
