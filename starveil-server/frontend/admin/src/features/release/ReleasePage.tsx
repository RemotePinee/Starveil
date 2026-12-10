import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { DataTable } from '@/components/ui/DataTable';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { Tooltip } from '@/components/ui/Tooltip';
import { useToast } from '@/components/ui/Toast';
import { AuthError, api } from '@/lib/api';
import { useAuthGuard } from '@/lib/auth-guard';
import { errorText } from '@/lib/errors';
import { ReleaseFormPane } from './ReleaseFormPane';
import {
  EMPTY_VERSION_FORM,
  installModeLabel,
  normalizeChangelog,
  toVersionForm,
  type VersionForm,
  type VersionPlatform,
  type VersionRow,
} from './releaseTypes';
import { useVersionInspect } from './useVersionInspect';

const EMPTY_VERSIONS: VersionRow[] = [];

type FilterTab = 'all' | VersionPlatform;

/** 版本下发页：支持 Android 与 iOS（软件源 IPA / 证书站分发页 / OTA 直装）统一发布管理。 */
export function ReleasePage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [filterTab, setFilterTab] = useState<FilterTab>('all');
  const [form, setForm] = useState<VersionForm>(EMPTY_VERSION_FORM);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (error) toast.error(error);
  }, [error, toast]);
  useEffect(() => {
    if (notice) toast.success(notice);
  }, [notice, toast]);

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

  const allRows = query.data ?? EMPTY_VERSIONS;
  const rows =
    filterTab === 'all'
      ? allRows
      : allRows.filter((item) => (item.platform === 'ios' ? 'ios' : 'android') === filterTab);
  const load = () => queryClient.invalidateQueries({ queryKey: ['versions'] });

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

  function clearForm(defaultPlatform?: VersionPlatform) {
    const nextPlat = defaultPlatform ?? (filterTab === 'ios' ? 'ios' : 'android');
    setForm({ ...EMPTY_VERSION_FORM, platform: nextPlat });
    resetInspect('');
  }

  async function save() {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('versions', {
        id: form.id,
        platform: form.platform,
        install_mode: form.platform === 'ios' ? form.install_mode : '',
        code: Number(form.code),
        name: form.name.trim(),
        url: form.url.trim(),
        sha256: form.sha256.trim(),
        force: form.force,
        changelog: normalizeChangelog(form.changelog),
      });
      setNotice('已保存并发布');
      clearForm(form.platform);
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

  async function copyEndpoint(path: string, label: string) {
    const full = `${window.location.origin}${path}`;
    try {
      await navigator.clipboard.writeText(full);
      toast.success(`已复制${label}：${full}`);
    } catch {
      toast.error(`复制失败，请手动复制：${full}`);
    }
  }

  useAuthGuard(authed);

  return (
    <div className="workbench with-list">
      <section className="pane">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">版本下发</h2>
          <span className="badge">{rows.length}</span>
          <div className="ml-2 flex gap-1">
            {(
              [
                ['all', '全部'],
                ['android', 'Android'],
                ['ios', 'iOS'],
              ] as const
            ).map(([key, label]) => (
              <button
                key={key}
                type="button"
                className={`rounded-chip px-2 py-0.5 text-mini ${
                  filterTab === key ? 'bg-tile2 text-fg' : 'text-fg3 hover:text-fg'
                }`}
                onClick={() => setFilterTab(key)}
              >
                {label}
              </button>
            ))}
          </div>
          <span className="flex-1" />
          <button
            type="button"
            className="btn btn-ghost"
            onClick={() => void copyEndpoint('/api/v1.main/iosSource.json', ' iOS 软件源')}
          >
            复制 iOS 软件源
          </button>
          <button type="button" className="btn btn-ghost" onClick={() => clearForm()}>
            新增
          </button>
          <button type="button" className="btn btn-ghost" onClick={() => void load()}>
            刷新
          </button>
        </div>

        <div className="pane-body">
          <DataTable
            idKey="id"
            actionsWidth="24%"
            rows={rows as unknown as Record<string, unknown>[]}
            columns={[
              {
                key: 'platform',
                label: '平台 / 模式',
                width: '12%',
                render: (row) => {
                  const plat = row.platform === 'ios' ? 'ios' : 'android';
                  return (
                    <span className="inline-flex items-center gap-1">
                      <span className="badge">{plat === 'ios' ? 'iOS' : 'Android'}</span>
                      <span className="text-micro text-fg3">
                        {installModeLabel(plat, String(row.install_mode ?? ''))}
                      </span>
                    </span>
                  );
                },
              },
              { key: 'code', label: '版本号', numeric: true, width: '6%' },
              { key: 'name', label: '版本名', strong: true, width: '8%' },
              {
                key: 'url',
                label: '下载地址',
                width: '27%',
                render: (row) => {
                  const full = String(row.url).trim();
                  if (!full) return <span className="text-fg3">—</span>;
                  return (
                    <Tooltip text={full}>
                      <span className="block truncate text-fg2">{shortURL(full)}</span>
                    </Tooltip>
                  );
                },
              },
              {
                key: 'force',
                label: '强制更新',
                width: '8%',
                render: (row) =>
                  row.force ? <span className="badge badge-warn">强制</span> : <span className="badge">可选</span>,
              },
              { key: 'created_at', label: '创建时间', width: '15%' },
            ]}
            actions={(row) => {
              const v = row as unknown as VersionRow;
              return (
                <>
                  <button
                    type="button"
                    className="rounded-chip px-2 py-1 text-mini text-fg2 hover:bg-tile2"
                    onClick={() => {
                      setForm(toVersionForm(v));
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
            客户端 GET v1.main/version?platform=android|ios 取各自平台最新已发布版本；iOS 软件源 JSON：/api/v1.main/iosSource.json，OTA 清单：/api/v1.main/iosManifest.plist
          </span>
        </div>
      </section>

      <SplitHandle target="list" />

      <ReleaseFormPane
        form={form}
        busy={busy}
        inspecting={inspecting}
        inspectStatus={inspectStatus}
        inspectError={inspectError}
        onChangeForm={setForm}
        onUrlChange={notifyUrlChange}
        onUrlBlur={triggerOnBlur}
        onRunInspect={(url) => void runInspect(url)}
        onClear={() => clearForm()}
        onSave={() => void save()}
      />
    </div>
  );
}

/**
 * shortURL 只留「域名 + 末尾片段」：整条直链（尤其是网盘解析地址）很长，
 * 平铺会把版本名和创建时间挤没；完整地址走 title 悬停查看。
 */
function shortURL(url: string): string {
  const text = url.trim();
  if (text === '') return '—';
  if (text.length <= 40) return text;
  try {
    const u = new URL(text);
    const tail = u.pathname.split('/').filter(Boolean).pop() ?? '';
    const keep = tail.length > 18 ? `…${tail.slice(-18)}` : tail;
    return `${u.host}/…${keep ? `/${keep}` : ''}`;
  } catch {
    return `…${text.slice(-38)}`;
  }
}
