/**
 * 采集分类绑定：对齐苹果 CMS 的 bind.php。
 *
 * 流程就是运营在插件后台做的那三步：
 *   1. 选采集源 → 拉源站分类（采集接口 ?ac=list 的 <class>）
 *   2. 每个源分类选一个本地分类 → 保存（写 collect_bind）
 *   3. 未绑定的源分类，采集时整条拒收，不会猜分类
 */
import { useEffect, useMemo, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { Select } from '@/components/ui/Select';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { useCategoriesLite, type CategoryItem } from '@/lib/use-categories';

type Source = { id: number; name: string; api_url: string; cjflag?: string };
type RemoteType = { type_id: string; type_name: string; bound?: boolean; imported?: number };
type Bind = { source_type_id: number; local_type_id: number };

const EMPTY_SOURCES: Source[] = [];
const EMPTY_CATS: CategoryItem[] = [];
const EMPTY_BINDS: Record<string, number> = {};
const EMPTY_REMOTE: RemoteType[] = [];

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
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [mutating, setMutating] = useState(false);
  // 清空是不可逆操作：第一次点击只改文案，再点一次才真的删
  const [confirmClear, setConfirmClear] = useState(false);

  useAuthGuard(authed);

  const sourcesQuery = useQuery({
    queryKey: ['collect', 'sources'],
    queryFn: async () => (await api.get<{ list: Source[] }>('collect/sources', undefined, { silent: true })).list ?? EMPTY_SOURCES,
    staleTime: 60_000,
    meta: { silent: true },
  });
  const catsQuery = useCategoriesLite();

  const bindsQuery = useQuery({
    queryKey: ['collect', 'binds', sourceID],
    queryFn: async () => {
      const bindRes = await api.get<{ list: Bind[] }>(`collect/binds?source_id=${sourceID}`);
      const map: Record<string, number> = {};
      for (const b of bindRes.list ?? []) map[String(b.source_type_id)] = b.local_type_id;
      return map;
    },
    enabled: sourceID !== '',
    staleTime: 30_000,
  });

  const typesQuery = useQuery({
    queryKey: ['collect', 'types', sourceID],
    queryFn: async () => (await api.get<{ list: RemoteType[] }>(`collect/types?source_id=${sourceID}`)).list ?? EMPTY_REMOTE,
    enabled: sourceID !== '',
    staleTime: 30_000,
  });

  useEffect(() => {
    const err = sourcesQuery.error ?? catsQuery.error;
    if (!err) return;
    if (err instanceof AuthError) setAuthed(false);
    else setError(errorText(err, '加载失败，请重试'));
  }, [sourcesQuery.error, catsQuery.error]);

  useEffect(() => {
    if (sourcesQuery.isSuccess) setAuthed(true);
  }, [sourcesQuery.isSuccess]);

  useEffect(() => {
    const err = typesQuery.error ?? bindsQuery.error;
    if (err) setError(errorText(err, '读取源站分类失败'));
  }, [typesQuery.error, bindsQuery.error]);

  const sources = sourcesQuery.data ?? EMPTY_SOURCES;
  const cats = catsQuery.data ?? EMPTY_CATS;
  const binds = sourceID ? (bindsQuery.data ?? EMPTY_BINDS) : EMPTY_BINDS;
  const remote = sourceID ? (typesQuery.data ?? EMPTY_REMOTE) : EMPTY_REMOTE;
  const busy = mutating || (sourceID !== '' && (bindsQuery.isFetching || typesQuery.isFetching));

  async function loadRemote() {
    if (!sourceID) {
      setError('先选采集源');
      return;
    }
    setError('');
    try {
      const res = await typesQuery.refetch();
      if (res.error) throw res.error;
      setNotice(`拉到 ${res.data?.length ?? 0} 个源站分类`);
    } catch (err) {
      setError(errorText(err, '拉取源站分类失败，请重试'));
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
    queryClient.setQueryData<Record<string, number>>(
      ['collect', 'binds', sourceID],
      (prev) => ({ ...(prev ?? EMPTY_BINDS), [typeID]: Number(localID) }),
    );
    void queryClient.invalidateQueries({ queryKey: ['collect', 'types', sourceID] });
    setNotice(`已绑定 ${typeName} → ${catLabel(localID)}`);
  }

  async function clearAll() {
    if (!confirmClear) {
      setConfirmClear(true);
      setNotice('再点一次「确认清空」会删掉这个源的全部绑定');
      return;
    }
    setMutating(true);
    try {
      const res = await api.post<{ deleted: number }>('collect/binds/clear', {
        source_id: Number(sourceID),
      });
      queryClient.setQueryData<Record<string, number>>(['collect', 'binds', sourceID], EMPTY_BINDS);
      void queryClient.invalidateQueries({ queryKey: ['collect', 'types', sourceID] });
      setNotice(`已清空 ${res.deleted} 条绑定`);
    } catch (err) {
      setError(errorText(err, '清空失败，请重试'));
    } finally {
      setMutating(false);
      setConfirmClear(false);
    }
  }

  /** unbind 解绑单个源分类。 */
  async function unbind(typeID: string) {
    await api.del(`collect/binds/${typeID}?source_id=${sourceID}`);
    queryClient.setQueryData<Record<string, number>>(
      ['collect', 'binds', sourceID],
      (prev) => {
        const next = { ...(prev ?? EMPTY_BINDS) };
        delete next[typeID];
        return next;
      },
    );
    void queryClient.invalidateQueries({ queryKey: ['collect', 'types', sourceID] });
    setNotice('已解绑');
  }

  const catLabel = (id: string) => cats.find((c) => String(c.id) === id)?.name ?? '—';
  const catOptions = useMemo(() => {
    const byId = new Map(cats.map((c) => [c.id, c.name]));
    return [
      { value: '0', label: '— 未绑定 —' },
      ...cats.map((c) => {
        const parentName = c.parent_id ? byId.get(c.parent_id) ?? '' : '';
        return { value: String(c.id), label: parentName ? `${parentName} / ${c.name}` : c.name };
      }),
    ];
  }, [cats]);

  return (
    <section className="pane">
      <div className="pane-head">
        <div className="flex flex-col gap-1">
          <span className="font-mono text-kicker uppercase tracking-[0.2em] text-fg3">Bind</span>
          <h3 className="text-sm font-bold tracking-tight text-fg">分类绑定</h3>
        </div>
        <span className="flex-1" />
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
