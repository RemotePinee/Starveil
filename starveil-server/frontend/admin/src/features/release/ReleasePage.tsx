import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import type { ReactNode } from 'react';
import { DataTable } from '@/components/ui/DataTable';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { FieldLabel } from '@/components/ui/Tooltip';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { formatInspectBytes, useVersionInspect } from './useVersionInspect';

/**
 * 版本下发：一个表单配一条 Android 版本，客户端 v1.main/version 取最新一条。
 *
 * 字段与客户端 VersionDto 一一对应：code 比 BuildConfig.VERSION_CODE 大才提示，
 * sha256 用于安装前校验，force 表示必须更新（弹窗关不掉）。
 */
type VersionRow = {
  id: number;
  code: number;
  name: string;
  url: string;
  sha256: string;
  force: boolean;
  changelog: string;
  created_at: string;
};

const EMPTY_VERSIONS: VersionRow[] = [];

type VersionForm = {
  id: number;
  code: string;
  name: string;
  url: string;
  sha256: string;
  force: boolean;
  changelog: string;
};

const EMPTY: VersionForm = {
  id: 0,
  code: '',
  name: '',
  url: '',
  sha256: '',
  force: false,
  changelog: '',
};

function toForm(row: VersionRow): VersionForm {
  return {
    id: row.id,
    code: String(row.code),
    name: row.name,
    url: row.url,
    sha256: row.sha256,
    force: Boolean(row.force),
    changelog: row.changelog,
  };
}

/** 更新说明按行存：一行一个改动点，客户端按行渲染，空行直接丢掉。 */
function normalizeChangelog(text: string): string {
  return text
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line !== '')
    .join('\n');
}

/** 版本下发页：表单 + 列表 + 删除。 */
export function ReleasePage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [form, setForm] = useState<VersionForm>(EMPTY);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);

  const query = useQuery({
    queryKey: ['versions'],
    queryFn: async () => (await api.get<{ list: VersionRow[] }>('versions')).list ?? EMPTY_VERSIONS,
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

  const rows = query.data ?? EMPTY_VERSIONS;
  const load = () => queryClient.invalidateQueries({ queryKey: ['versions'] });

  // 与服务端同一套规则，这里只是即时提示：https、64 位小写 hex、正整数版本号
  const codeValue = Number(form.code);
  const badCode = form.code.trim() === '' || !Number.isInteger(codeValue) || codeValue <= 0;
  const badURL = !/^https:\/\/.+/i.test(form.url.trim());
  const badSHA = !/^[0-9a-f]{64}$/.test(form.sha256.trim());

  const {
    inspecting,
    status: inspectStatus,
    inspectError,
    reset: resetInspect,
    runInspect,
    notifyUrlChange,
    triggerOnBlur,
  } = useVersionInspect({
    onAuthError: () => setAuthed(false),
    onResolved: (res) => {
      setForm((prev) => ({
        ...prev,
        code: res.code > 0 ? String(res.code) : prev.code,
        name: res.name || prev.name,
        sha256: res.sha256 || prev.sha256,
      }));
      toast.success(`已自动填入版本号 ${res.code} / ${res.name || '未知版本名'} 与 SHA-256`);
    },
  });

  function clearForm() {
    setForm(EMPTY);
    resetInspect('');
  }

  async function save() {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('versions', {
        id: form.id,
        code: codeValue,
        name: form.name.trim(),
        url: form.url.trim(),
        sha256: form.sha256.trim(),
        force: form.force,
        changelog: normalizeChangelog(form.changelog),
      });
      setNotice('已保存并发布');
      clearForm();
      await load();
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(errorText(err, '保存失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  async function remove(id: number) {
    setNotice('');
    try {
      await api.del(`versions/${id}`);
      if (form.id === id) clearForm();
      await load();
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(errorText(err, '删除失败，请重试'));
    }
  }

  useAuthGuard(authed);


  return (
    <div className="workbench with-list">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">版本下发</h2>
          <span className="badge">{rows.length}</span>
          <span className="flex-1" />
          <button type="button" className="btn btn-ghost" onClick={clearForm}>
            新增
          </button>
          <button type="button" className="btn btn-ghost" onClick={() => void load()}>
            刷新
          </button>
        </div>
        <div className="pane-body">
          <DataTable
            idKey="id"
            rows={rows as unknown as Record<string, unknown>[]}
            columns={[
              { key: 'code', label: '版本号', numeric: true, width: 'w-24' },
              { key: 'name', label: '版本名', strong: true },
              {
                key: 'url',
                label: '下载地址',
                render: (row) => <span className="text-fg2">{shortURL(String(row.url))}</span>,
              },
              {
                key: 'force',
                label: '强制更新',
                width: 'w-24',
                render: (row) =>
                  row.force ? (
                    <span className="badge badge-warn">强制</span>
                  ) : (
                    <span className="badge">可选</span>
                  ),
              },
              { key: 'created_at', label: '创建时间' },
            ]}
            actions={(row) => {
              const v = row as unknown as VersionRow;
              return (
                <>
                  <button
                    type="button"
                    className="rounded-chip px-2 py-1 text-mini text-fg2 hover:bg-tile2"
                    onClick={() => {
                      setForm(toForm(v));
                      resetInspect(v.url);
                    }}
                  >
                    编辑
                  </button>
                  <button
                    type="button"
                    className="btn-danger ml-1 rounded-chip px-2 py-1 text-mini"
                    disabled={busy}
                    onClick={() => void remove(v.id)}
                  >
                    删除
                  </button>
                </>
              );
            }}
          />
        </div>
        <div className="pane-foot">
          <span className="text-micro text-fg3">
            客户端 GET v1.main/version 会拿到 {'{code,name,url,sha256,force,changelog}'}，取最新一条已发布版本（站点设置未单独填写下载链接时，Web 顶栏二维码也会自动读取此处最新地址）
          </span>
        </div>
      </section>

      <SplitHandle target="list" />

      <section className="pane">
        <div className="pane-head">
          <h3 className="text-sm font-semibold text-fg">
            {form.id ? `编辑版本 #${form.id}` : '新增版本'}
          </h3>
          {form.force ? <span className="badge badge-warn">强制更新</span> : null}
        </div>
        <div className="pane-body">
          <div className="grid grid-cols-2 gap-3 p-4">
            <Field label="版本号 code" hint="正整数，与客户端 VERSION_CODE 比较；大才提示更新">
              <input
                className="ctl"
                inputMode="numeric"
                value={form.code}
                onChange={(e) => setForm({ ...form, code: e.target.value })}
              />
              {form.code.trim() !== '' && badCode ? (
                <span className="text-micro text-tomato">版本号必须是正整数</span>
              ) : null}
            </Field>
            <Field label="版本名 name" hint="展示给用户看的版本，例如 1.4.0">
              <input
                className="ctl"
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
              />
            </Field>

            <div className="col-span-2">
              <Field
                label="下载地址 url"
                hint="填入公网 https 安装包直链后自动校验并回填 code / name / sha256；支持手动点右侧按钮重算"
              >
                <div className="flex items-center gap-2">
                  <input
                    className="ctl flex-1"
                    value={form.url}
                    placeholder="https://..."
                    onChange={(e) => {
                      const next = e.target.value;
                      setForm((prev) => ({ ...prev, url: next }));
                      notifyUrlChange(next);
                    }}
                    onBlur={() => triggerOnBlur(form.url)}
                  />
                  <button
                    type="button"
                    className="btn btn-ghost shrink-0"
                    disabled={inspecting || badURL}
                    onClick={() => void runInspect(form.url)}
                  >
                    {inspecting ? '校验中…' : '自动识别'}
                  </button>
                </div>
                {form.url.trim() !== '' && badURL ? (
                  <span className="text-micro text-tomato">下载地址必须以 https:// 开头</span>
                ) : inspectError ? (
                  <span className="text-micro text-tomato">{inspectError}</span>
                ) : inspectStatus?.status === 'running' ? (
                  <span className="text-micro text-fg2">
                    正在下载校验安装包…
                    {inspectStatus.downloaded > 0
                      ? ` ${formatInspectBytes(inspectStatus.downloaded)}${
                          inspectStatus.total > 0 ? ` / ${formatInspectBytes(inspectStatus.total)}` : ''
                        }`
                      : ''}
                  </span>
                ) : inspectStatus?.status === 'done' ? (
                  <span className="text-micro text-success">
                    已校验：{inspectStatus.package || 'APK'} · code {inspectStatus.code} · {inspectStatus.name}（
                    {formatInspectBytes(inspectStatus.downloaded)}）
                    {!inspectStatus.has_content_length ? '；提示：响应头缺 Content-Length，客户端进度条不显示百分比' : ''}
                  </span>
                ) : null}
              </Field>
            </div>

            <div className="col-span-2">
              <Field
                label="安装包 sha256"
                hint="64 位小写十六进制，客户端下载完逐位校验；与服务端不一致就拒绝安装"
              >
                <input
                  className="ctl font-mono text-mini"
                  value={form.sha256}
                  onChange={(e) => setForm({ ...form, sha256: e.target.value })}
                />
                {form.sha256.trim() !== '' ? (
                  <span className={`text-micro ${badSHA ? 'text-tomato' : 'text-success'}`}>
                    {badSHA
                      ? `当前 ${form.sha256.trim().length} 位，需要 64 位小写 hex`
                      : '格式正确'}
                  </span>
                ) : null}
              </Field>
            </div>

            <div className="col-span-2">
              <Field label="更新说明 changelog" hint="一行一条，客户端按行渲染；空行会被丢掉">
                <textarea
                  className="ctl"
                  rows={6}
                  value={form.changelog}
                  onChange={(e) => setForm({ ...form, changelog: e.target.value })}
                />
              </Field>
            </div>

            <Toggle
              label="强制更新"
              hint="开启后客户端更新弹窗无法关闭，必须更新后才能继续使用"
              on={form.force}
              onChange={(v) => setForm({ ...form, force: v })}
            />
          </div>
        </div>
        <div className="pane-foot">
          <span className="text-micro text-fg3">保存即发布，客户端下次启动检查时生效</span>
          <span className="flex-1" />
          <button type="button" className="btn btn-ghost" onClick={clearForm}>
            清空
          </button>
          <button
            type="button"
            className="btn btn-primary"
            disabled={busy || form.name.trim() === '' || badCode || badURL || badSHA}
            onClick={() => void save()}
          >
            {busy ? '保存中…' : '保存并发布'}
          </button>
        </div>
      </section>

    </div>
  );
}

/** shortURL 只留域名与结尾：整条 APK 地址很长，铺在表里会把版本名挤没。 */
function shortURL(url: string): string {
  const text = url.trim();
  if (text === '') return '—';
  return text.length > 48 ? `…${text.slice(-46)}` : text;
}

function Field({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <FieldLabel label={label} hint={hint} />
      {children}
    </div>
  );
}

function Toggle({
  label,
  hint,
  on,
  onChange,
}: {
  label: string;
  hint?: string;
  on: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <div className="col-span-2 flex items-center justify-between">
      <FieldLabel label={label} hint={hint} />
      <button
        type="button"
        role="switch"
        aria-checked={on}
        onClick={() => onChange(!on)}
        className={`h-5 w-9 shrink-0 rounded-pill transition-colors ${on ? 'bg-lime' : 'bg-tile2'}`}
      >
        <span
          className={`block h-4 w-4 rounded-pill bg-canvas transition-transform ${
            on ? 'translate-x-4' : 'translate-x-0.5'
          }`}
        />
      </button>
    </div>
  );
}
