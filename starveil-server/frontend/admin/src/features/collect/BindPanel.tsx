/**
 * 采集分类绑定：对齐苹果 CMS 的 bind.php。
 *
 * 流程就是运营在插件后台做的那三步：
 *   1. 选采集源 → 拉源站分类（采集接口 ?ac=list 的 <class>）
 *   2. 每个源分类选一个本地分类 → 保存（写 collect_bind）
 *   3. 未绑定的源分类，采集时整条拒收，不会猜分类
 */
import { useCallback, useEffect, useState } from 'react';
import { useToast } from '@/components/ui/Toast';
import { Select } from '@/components/ui/Select';
import { Toast } from '@/components/ui/Toast';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';

type Source = { id: number; name: string; api_url: string; cjflag?: string };
type RemoteType = { type_id: string; type_name: string };
type Bind = { source_type_id: number; local_type_id: number };
type Category = { id: number; name: string; parent_id?: number };

/*
 * 分类绑定面板。
 *
 * sourceID 受控：由采集页统一持有，上下两块的采集源始终是同一个。
 * 之前这里自己存了一份 state，于是在上面切了源、下面还是旧源的绑定，
 * 每次采集都要重新绑一遍——绑定其实早就存在库里。
 */
export function BindPanel({
  sourceID,
  onSourceChange,
}: {
  sourceID: string;
  onSourceChange: (id: string) => void;
}) {
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  const [sources, setSources] = useState<Source[]>([]);
  const [cats, setCats] = useState<Category[]>([]);
  const [remote, setRemote] = useState<RemoteType[]>([]);
  const [binds, setBinds] = useState<Record<string, number>>({});
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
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
      else setError(errorText(err, '加载失败，请重试'));
    }
  }, []);

  useEffect(() => {
    void loadSources();
  }, [loadSources]);

  /**
   * 切源时同时读两样：已有的绑定，和源站的分类列表。
   *
   * 源站分类之前要点「拉取源站分类」才出现，于是每次进这个页面都是一片空白，
   * 像没配过一样——而它本来就是「这个源有哪些分类」的固定信息，跟着源走。
   * 手动按钮保留：源站新增分类时可以点它重新拉。
   */
  useEffect(() => {
    if (!sourceID) {
      setBinds({});
      setRemote([]);
      return;
    }
    let stale = false;
    setBusy(true);
    void Promise.all([
      api.get<{ list: Bind[] }>(`collect/binds?source_id=${sourceID}`),
      api.get<{ list: RemoteType[] }>(`collect/types?source_id=${sourceID}`),
    ])
      .then(([bindRes, typeRes]) => {
        if (stale) return;
        const map: Record<string, number> = {};
        for (const b of bindRes.list ?? []) map[String(b.source_type_id)] = b.local_type_id;
        setBinds(map);
        setRemote(typeRes.list ?? []);
      })
      .catch((err) => {
        if (stale) return;
        setBinds({});
        setRemote([]);
        setError(errorText(err, '读取源站分类失败'));
      })
      .finally(() => {
        if (!stale) setBusy(false);
      });
    // 快速切源时丢掉前一个源的结果，否则慢的那个回来会覆盖当前源
    return () => { stale = true; };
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
      setError(errorText(err, '拉取源站分类失败，请重试'));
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
      setError(errorText(err, '清空失败，请重试'));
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
        <Toast text={notice} />
        <Select
          className="w-48"
          value={sourceID}
          options={[
            { value: '', label: '选择采集源' },
            ...sources.map((s) => ({ value: String(s.id), label: s.name })),
          ]}
          onChange={onSourceChange}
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
