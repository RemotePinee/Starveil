/**
 * 采集分类绑定：对齐苹果 CMS 的 bind.php。
 *
 * 流程就是运营在插件后台做的那三步：
 *   1. 选采集源 → 拉源站分类（采集接口 ?ac=list 的 <class>）
 *   2. 每个源分类选一个本地分类 → 保存（写 collect_bind）
 *   3. 未绑定的源分类，采集时整条拒收，不会猜分类
 */
import { useCallback, useEffect, useState } from 'react';
import { Select } from '@/components/ui/Select';
import { Toast } from '@/components/ui/Toast';
import { ApiError, AuthError, api } from '@/lib/api';
import { useAuthGuard } from '@/lib/auth-guard';

type Source = { id: number; name: string; api_url: string; cjflag?: string };
type RemoteType = { type_id: string; type_name: string };
type Bind = { source_type_id: number; local_type_id: number };
type Category = { id: number; name: string; parent_id?: number };

export function BindPanel() {
  const [authed, setAuthed] = useState(true);
  const [sources, setSources] = useState<Source[]>([]);
  const [cats, setCats] = useState<Category[]>([]);
  const [sourceID, setSourceID] = useState('');
  const [remote, setRemote] = useState<RemoteType[]>([]);
  const [binds, setBinds] = useState<Record<string, number>>({});
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  // 清空是不可逆操作：第一次点击只改文案，再点一次才真的删
  const [confirmClear, setConfirmClear] = useState(false);

  useAuthGuard(authed);

  const loadSources = useCallback(async () => {
    try {
      const [s, c] = await Promise.all([
        api.get<{ list: Source[] }>('collect/sources'),
        api.get<{ list: Category[] }>('categories'),
      ]);
      setSources(s.list ?? []);
      setCats(c.list ?? []);
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(err instanceof ApiError ? err.message : '加载失败');
    }
  }, []);

  useEffect(() => {
    void loadSources();
  }, [loadSources]);

  /** 切源时把已有的绑定读回来，表单才有初值。 */
  useEffect(() => {
    if (!sourceID) {
      setBinds({});
      return;
    }
    void api
      .get<{ list: Bind[] }>(`collect/binds?source_id=${sourceID}`)
      .then((res) => {
        const map: Record<string, number> = {};
        for (const b of res.list ?? []) map[String(b.source_type_id)] = b.local_type_id;
        setBinds(map);
      })
      .catch(() => setBinds({}));
  }, [sourceID]);

  async function loadRemote() {
    if (!sourceID) {
      setError('先选采集源');
      return;
    }
    setBusy(true);
    setError('');
    try {
      const res = await api.get<{ list: RemoteType[] }>(`collect/types?source_id=${sourceID}`);
      setRemote(res.list ?? []);
      setNotice(`拉到 ${res.list?.length ?? 0} 个源站分类`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '拉取源站分类失败');
    } finally {
      setBusy(false);
    }
  }

  async function save(typeID: string, typeName: string, localID: string) {
    const src = sources.find((s) => String(s.id) === sourceID);
    if (!src) return;
    await api.post('collect/binds', {
      source_id: src.id,
      cjflag: src.cjflag ?? '',
      source_type_id: Number(typeID),
      source_type_name: typeName,
      local_type_id: Number(localID),
    });
    setBinds((prev) => ({ ...prev, [typeID]: Number(localID) }));
    setNotice(`已绑定 ${typeName} → ${catLabel(localID)}`);
  }

  async function clearAll() {
    if (!confirmClear) {
      setConfirmClear(true);
      setNotice('再点一次「确认清空」会删掉这个源的全部绑定');
      return;
    }
    setBusy(true);
    try {
      const res = await api.post<{ deleted: number }>('collect/binds/clear', {
        source_id: Number(sourceID),
      });
      setBinds({});
      setNotice(`已清空 ${res.deleted} 条绑定`);
    } catch (err) {
      setError(err instanceof ApiError ? err.message : '清空失败');
    } finally {
      setBusy(false);
      setConfirmClear(false);
    }
  }

  /** unbind 解绑单个源分类。 */
  async function unbind(typeID: string) {
    await api.del(`collect/binds/${typeID}?source_id=${sourceID}`);
    setBinds((prev) => {
      const next = { ...prev };
      delete next[typeID];
      return next;
    });
    setNotice('已解绑');
  }

  const catLabel = (id: string) => cats.find((c) => String(c.id) === id)?.name ?? '—';
  const parentOf = (c: Category) => cats.find((x) => x.id === c.parent_id)?.name ?? '';
  const catOptions = [
    { value: '0', label: '— 未绑定 —' },
    ...cats.map((c) => ({ value: String(c.id), label: parentOf(c) ? `${parentOf(c)} / ${c.name}` : c.name })),
  ];

  return (
    <section className="pane">
      <div className="pane-head">
        <div className="flex flex-col gap-1">
          <span className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">Bind</span>
          <h3 className="text-sm font-bold tracking-tight text-fg">分类绑定</h3>
        </div>
        <span className="flex-1" />
        {error ? <span className="text-xs text-tomato">{error}</span> : null}
        <Toast text={notice} />
        <Select
          className="w-48"
          value={sourceID}
          options={[
            { value: '', label: '选择采集源' },
            ...sources.map((s) => ({ value: String(s.id), label: s.name })),
          ]}
          onChange={setSourceID}
          ariaLabel="采集源"
        />
        <button type="button" className="btn btn-ghost" disabled={busy} onClick={() => void loadRemote()}>
          {busy ? '拉取中…' : '拉取源站分类'}
        </button>
        <button
          type="button"
          className="btn btn-ghost"
          disabled={!sourceID || busy}
          onClick={() => void clearAll()}
        >
          {confirmClear ? '确认清空' : '清空绑定'}
        </button>
      </div>

      <div className="scroll-stable pane-body p-3">
        {remote.length === 0 ? (
          <p className="empty">选采集源后点「拉取源站分类」</p>
        ) : (
          <div className="flex flex-col gap-0.5">
            {remote.map((t) => {
              const current = binds[t.type_id] ?? 0;
              return (
                <div key={t.type_id} className="flex items-center gap-2 rounded-control px-2 py-1.5 hover:bg-tile2">
                  <span className="w-10 shrink-0 font-mono text-kicker text-fg3">#{t.type_id}</span>
                  <span className="min-w-0 flex-1 truncate text-mini text-fg">{t.type_name}</span>
                  <Select
                    className="w-56"
                    value={String(current)}
                    options={catOptions}
                    ariaLabel={`${t.type_name} 的本地分类`}
                    onChange={(v) => void save(t.type_id, t.type_name, v)}
                  />
                  <span className="w-16 shrink-0 text-kicker text-fg3">
                    {current > 0 ? catLabel(String(current)) : '未绑定'}
                  </span>
                  {current > 0 ? (
                    <button type="button" className="row-act row-act-danger" onClick={() => void unbind(t.type_id)}>
                      解绑
                    </button>
                  ) : (
                    <span className="w-10" />
                  )}
                </div>
              );
            })}
          </div>
        )}
      </div>
    </section>
  );
}
