import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { DataTable } from '@/components/ui/DataTable';
import { Select } from '@/components/ui/Select';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { TwoFactorCard } from './TwoFactorCard';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';

type AdminAccount = {
  id: number;
  username: string;
  status: string;
  last_login_at: string;
  last_login_ip: string;
  created_at: string;
};

const EMPTY_ADMINS: AdminAccount[] = [];

/** 后台管理员账号：新增 / 改密 / 启停。 */
export function AdminUsersPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [resetID, setResetID] = useState('');
  const [resetPwd, setResetPwd] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);
  // 两步确认：`del:<id>` / `status:<id>`，避免一键停用或删号
  const [confirmKey, setConfirmKey] = useState('');

  useAuthGuard(authed);

  const query = useQuery({
    queryKey: ['adminusers'],
    queryFn: async () => (await api.get<{ list: AdminAccount[] }>('adminusers')).list ?? EMPTY_ADMINS,
  });

  useEffect(() => {
    if (query.isSuccess) setAuthed(true);
  }, [query.isSuccess]);

  useEffect(() => {
    if (!query.error) return;
    if (query.error instanceof AuthError) setAuthed(false);
    else setError(errorText(query.error, '加载失败，请重试'));
  }, [query.error]);

  const rows = query.data ?? EMPTY_ADMINS;
  const load = () => queryClient.invalidateQueries({ queryKey: ['adminusers'] });

  async function create() {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('adminusers', { username: username.trim(), password });
      setUsername('');
      setPassword('');
      setNotice('已创建');
      await load();
    } catch (err) {
      setError(errorText(err, '创建失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  async function resetPassword() {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('adminusers/password', { id: Number(resetID), password: resetPwd });
      setResetID('');
      setResetPwd('');
      setNotice('口令已重置，该账号需重新登录');
    } catch (err) {
      setError(errorText(err, '重置失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  async function toggle(row: AdminAccount) {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('adminusers/status', {
        id: row.id,
        status: row.status === 'active' ? 'disabled' : 'active',
      });
      await load();
    } catch (err) {
      setError(errorText(err, '更新失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  async function remove(row: AdminAccount) {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.del(`adminusers/${row.id}`);
      setNotice(`已删除 ${row.username}，其会话已失效`);
      await load();
    } catch (err) {
      setError(errorText(err, '删除失败，请重试'));
    } finally {
      setBusy(false);
    }
  }


  return (
    <div className="workbench with-side">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">管理员</h2>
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
              { key: 'id', label: 'ID', width: 'w-16' },
              { key: 'username', label: '账号', strong: true },
              { key: 'status', label: '状态', width: 'w-28', render: (row) => statusBadge(String(row.status)) },
              { key: 'last_login_at', label: '最近登录' },
              { key: 'last_login_ip', label: '来源 IP' },
              { key: 'created_at', label: '创建时间' },
            ]}
            actions={(row) => {
              const a = row as unknown as AdminAccount;
              return (
                <>
                  <button
                    type="button"
                    className="rounded-chip px-2 py-1 text-xs text-fg2 hover:bg-tile2"
                    onClick={() => {
                      setResetID(String(a.id));
                      setResetPwd('');
                    }}
                  >
                    改密
                  </button>
                  <button
                    type="button"
                    className="ml-1 rounded-chip px-2 py-1 text-xs text-fg2 hover:bg-tile2"
                    disabled={busy}
                    onClick={() => {
                      if (confirmKey !== `status:${a.id}`) {
                        setConfirmKey(`status:${a.id}`);
                        setNotice(
                          `再点一次确认${a.status === 'active' ? '停用' : '启用'}「${a.username}」，会话会立即失效`,
                        );
                        return;
                      }
                      setConfirmKey('');
                      void toggle(a);
                    }}
                  >
                    {confirmKey === `status:${a.id}`
                      ? `确认${a.status === 'active' ? '停用' : '启用'}`
                      : a.status === 'active'
                        ? '停用'
                        : '启用'}
                  </button>
                  <button
                    type="button"
                    className="btn-danger ml-1 rounded-chip px-2 py-1 text-xs"
                    disabled={busy}
                    onClick={() => {
                      if (confirmKey !== `del:${a.id}`) {
                        setConfirmKey(`del:${a.id}`);
                        setNotice(`再点一次确认删除「${a.username}」，删掉后只能重建账号`);
                        return;
                      }
                      setConfirmKey('');
                      void remove(a);
                    }}
                  >
                    {confirmKey === `del:${a.id}` ? '确认删除' : '删除'}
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
          <h3 className="text-sm font-semibold text-fg">新建 / 改密</h3>
        </div>
        <div className="pane-body">
          <div className="flex flex-col gap-3 p-4">
            <TwoFactorCard />
            <label className="flex flex-col gap-1.5" htmlFor="admin-new-username">
              <span className="text-xs text-fg3">新账号名</span>
              <input className="ctl" id="admin-new-username" value={username} onChange={(e) => setUsername(e.target.value)} />
            </label>
            <label className="flex flex-col gap-1.5" htmlFor="admin-new-password">
              <span className="text-xs text-fg3">初始口令（至少 8 位）</span>
              <input
                className="ctl" id="admin-new-password"
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
              />
            </label>
            <button
              type="button"
              className="btn btn-primary"
              disabled={busy || username.trim() === '' || password.length < 8}
              onClick={() => void create()}
            >
              创建账号
            </button>

            <div className="my-1 h-px bg-line" />

            <label className="flex flex-col gap-1.5" htmlFor="admin-reset-id">
              <span className="text-xs text-fg3">重置哪个账号</span>
              <Select
                id="admin-reset-id"
                value={resetID}
                options={rows.map((row) => ({ value: String(row.id), label: `${row.username}（#${row.id}）` }))}
                onChange={setResetID}
                ariaLabel="重置哪个账号"
                placeholder="选择账号"
              />
            </label>
            <label className="flex flex-col gap-1.5" htmlFor="admin-reset-password">
              <span className="text-xs text-fg3">新口令（至少 8 位）</span>
              <input
                className="ctl" id="admin-reset-password"
                type="password"
                value={resetPwd}
                onChange={(e) => setResetPwd(e.target.value)}
              />
            </label>
            <button
              type="button"
              className="btn btn-ghost"
              disabled={busy || resetID === '' || resetPwd.length < 8}
              onClick={() => void resetPassword()}
            >
              重置口令
            </button>
            <p className="text-xs text-fg3">重置口令会同时清除该账号的两步验证；重置、停用或删除都会立即吊销已登录会话。</p>
          </div>
        </div>
      </section>
    </div>
  );
}

/** statusBadge 用固定宽度的徽标，避免 active/disabled 文案长度不同把列挤动。 */
function statusBadge(status: string) {
  const active = status === 'active';
  return (
    <span className={`badge w-16 justify-center ${active ? 'badge-ok' : 'badge-warn'}`}>
      {active ? '启用' : '停用'}
    </span>
  );
}
