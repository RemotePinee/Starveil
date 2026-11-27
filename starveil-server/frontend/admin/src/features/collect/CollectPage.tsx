import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useToast } from '@/components/ui/Toast';
import { Link } from '@tanstack/react-router';
import { Select } from '@/components/ui/Select';
import { CollectPreviewModal, type CollectScope } from './CollectPreviewModal';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { BindPanel } from './BindPanel';
import { BatchEnqueuePanel } from './BatchEnqueuePanel';

type LastJob = {
  id?: string;
  source?: string;
  pages?: number;
  imported?: number;
  skipped?: number;
  attempts?: number;
  at?: string;
  error?: string;
};

type Checkpoint = {
  source_id: number;
  source_name: string;
  job_id: number;
  pages: number;
  pages_done: number;
  next_page: number;
  imported: number;
  updated: number;
  status: string;
  error: string;
};

type Status = { enabled: boolean; paused?: boolean; queued?: number; dead?: number; current?: unknown; last?: LastJob; checkpoints?: Checkpoint[] };
type Source = { id: number; name: string; api_url: string; status: string };

const DEFAULT_STATUS: Status = { enabled: false };
const EMPTY_SOURCES: Source[] = [];

/**
 * 采集页：新建采集 + 分类绑定。
 *
 * 队列明细、采集历史、最近一次任务都在 /collect/logs；这一页只做操作，
 * 所以是两栏：左边分类绑定（要宽，一行一个分类），右边新建采集（表单，窄栏够用）。
 */
export function CollectPage() {
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const toast = useToast();
  const [sourceID, setSourceID] = useState('');
  const [source, setSource] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  // 错误与提示都走右下角浮层：留在页面里会顶动布局
  useEffect(() => { if (error) toast.error(error); }, [error, toast]);
  useEffect(() => { if (notice) toast.success(notice); }, [notice, toast]);
  const [busy, setBusy] = useState(false);
  // 预览弹窗：选好源点「预览并采集」才打开，先把源站目录摊开
  const [previewing, setPreviewing] = useState(false);

  const statusQuery = useQuery({
    queryKey: ['collect', 'status'],
    queryFn: () => api.get<Status>('collect/status', undefined, { silent: true }),
    refetchInterval: (q) => (q.state.data?.current || (q.state.data?.queued ?? 0) > 0 ? 4000 : 15_000),
    staleTime: 4000,
    meta: { silent: true },
  });

  const sourcesQuery = useQuery({
    queryKey: ['collect', 'sources'],
    queryFn: async () => (await api.get<{ list: Source[] }>('collect/sources', undefined, { silent: true })).list ?? EMPTY_SOURCES,
    staleTime: 60_000,
    meta: { silent: true },
  });

  useEffect(() => {
    if (statusQuery.isSuccess) setAuthed(true);
  }, [statusQuery.isSuccess]);

  useEffect(() => {
    const err = statusQuery.error ?? sourcesQuery.error;
    if (!err) return;
    if (err instanceof AuthError) setAuthed(false);
    else setError(errorText(err, '加载失败，请重试'));
  }, [statusQuery.error, sourcesQuery.error]);

  const status = statusQuery.data ?? DEFAULT_STATUS;
  const sources = sourcesQuery.data ?? EMPTY_SOURCES;

  const refreshCollect = () => Promise.all([
    queryClient.invalidateQueries({ queryKey: ['collect', 'status'] }),
    queryClient.invalidateQueries({ queryKey: ['collect', 'jobs'] }),
    queryClient.invalidateQueries({ queryKey: ['collect', 'queue'] }),
    queryClient.invalidateQueries({ queryKey: ['shell', 'collect-current'] }),
  ]);

  /*
   * 入队一次采集。
   *
   * scope 决定 recent_hours（苹果CMS 的 h 参数）：
   *   day  → 24   只采当天更新的
   *   week → 168  只采本周更新的
   *   all  → 0    不限制，按页数全量
   * 之前的表单只能填页数，等于永远全量；增量是采集最常用的场景，必须有。
   */
  /**
   * 入队一次采集。
   *
   * ids 非空 → 按源站影片 id 采（ac=detail&ids=）；
   * sourceTypeID > 0 → 只采该源分类（苹果CMS 的 t）；
   * 都不给 → 按 pages / recent_hours 翻列表。
   */
  async function enqueue(
    pagesArg: number,
    scope: CollectScope,
    ids?: number[],
    sourceTypeID?: number,
  ) {
    const hours = scope === 'day' ? 24 : scope === 'week' ? 168 : 0;
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('collect/enqueue', {
        source_id: sourceID ? Number(sourceID) : 0,
        source_url: source.trim(),
        pages: pagesArg,
        recent_hours: hours,
        // 非空表示「只采这几部」，后端走 ac=detail&ids=
        ids: ids ?? [],
        // 非 0 表示「只采这个源分类」，后端走 t=
        source_type_id: sourceTypeID ?? 0,
      });
      setNotice(scope === 'all' ? '已入队，worker 会在后台处理' : '已入队（只采最近更新）');
      setPreviewing(false);
      void refreshCollect();
    } catch (err) {
      setError(errorText(err, '入队失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  async function resumeCheckpoint(jobID: number, nextPage: number) {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post('collect/resume', { job_id: jobID });
      setNotice(`已恢复断点任务，将从第 ${nextPage} 页继续采集`);
      void refreshCollect();
    } catch (err) {
      setError(errorText(err, '断点续采失败'));
    } finally {
      setBusy(false);
    }
  }

  useAuthGuard(authed);

  const activeCheckpoint = (status.checkpoints ?? []).find((c) => String(c.source_id) === sourceID)
    ?? (sourceID === '' ? status.checkpoints?.[0] : undefined);

  return (
    <>
      {/*
       * 三列：分类绑定 | 分隔条 | 新建采集。
       * 用 with-side 而不是自己 flex：侧栏宽度由 --sf-side-width 统一控制，
       * 和后台其它页的侧栏同宽；新建采集是表单，铺满整屏会把输入框拉成一条长带。
       */}
      <div className="workbench with-side min-h-0 flex-1">
        <div className="grid min-h-0">
          <BindPanel sourceID={sourceID} onSourceChange={setSourceID} />
        </div>

        <SplitHandle target="side" />

        <section className="pane min-h-0">
          <div className="pane-head">
            <h3 className="text-sm font-semibold text-fg">新建采集</h3>
            <span className="flex-1" />
            <Link to="/collect/logs" className="btn btn-ghost">队列与日志</Link>
          </div>

          <div className="pane-body">
            <div className="flex flex-col gap-3 p-4">
              <label className="flex flex-col gap-1.5" htmlFor="collect-source">
                <span className="text-xs text-fg3">选择采集源</span>
                <Select
                  value={sourceID}
                  placeholder="手动填写地址"
                  options={[
                    { value: '', label: '手动填写地址' },
                    ...sources.map((s) => ({ value: String(s.id), label: s.name })),
                  ]}
                  onChange={setSourceID}
                  ariaLabel="采集源" id="collect-source"
                />
              </label>

              {/* 地址输入只在「手动填写地址」时出现：选了下拉已经有地址，再显示一遍是重复 */}
              {sourceID === '' ? (
                <label className="flex flex-col gap-1.5" htmlFor="collect-source-url">
                  <span className="text-xs text-fg3">采集源地址</span>
                  <input
                    className="ctl" id="collect-source-url"
                    placeholder="https://example.com"
                    value={source}
                    onChange={(e) => setSource(e.target.value)}
                  />
                  <span className="text-xs text-fg3">填写 macCMS 兼容站点根地址，不带 /api.php</span>
                </label>
              ) : null}

              <p className="text-xs text-fg3">
                {sourceID === ''
                  ? '手填地址只能直接入队；要预览目录与绑定状态，请先在上面选中已保存的采集源。'
                  : '点「预览并采集」可以浏览源站目录、按关键字搜索，再选采当天 / 采本周 / 采全部（发起新采集会覆盖该源旧断点）。'}
              </p>

              {activeCheckpoint ? (
                <div className="flex flex-col gap-2 rounded-control border border-line/40 bg-tile2 p-3">
                  <div className="flex items-center gap-2">
                    <span className="badge badge-warn">有可续采断点</span>
                    <span className="text-xs font-semibold text-fg">{activeCheckpoint.source_name}</span>
                  </div>
                  <p className="font-mono text-mini text-fg2">
                    上次停在第 {activeCheckpoint.next_page} 页（已完成 {activeCheckpoint.pages_done}
                    {activeCheckpoint.pages > 0 ? `/${activeCheckpoint.pages}` : ''} 页 · 新增 {activeCheckpoint.imported} 部 · 更新 {activeCheckpoint.updated ?? 0} 部）
                  </p>
                  {activeCheckpoint.error ? (
                    <p className="truncate text-mini text-tomato" title={activeCheckpoint.error}>
                      原因：{activeCheckpoint.error}
                    </p>
                  ) : null}
                  <div className="flex items-center gap-2 pt-1">
                    <button
                      type="button"
                      className="btn btn-sm btn-primary"
                      disabled={busy || !status.enabled}
                      onClick={() => void resumeCheckpoint(activeCheckpoint.job_id, activeCheckpoint.next_page)}
                    >
                      从第 {activeCheckpoint.next_page} 页断点续采
                    </button>
                  </div>
                </div>
              ) : null}

              {/* 放在带 p-4 的内容列里，跟上面的断点卡同一个左边界；放外面会贴容器边 */}
              {sourceID !== '' ? <BatchEnqueuePanel sourceID={sourceID} /> : null}
            </div>
          </div>

          <div className="pane-foot">
            <span className="flex-1" />
            <button
              type="button"
              className="btn btn-primary"
              /*
               * 预览必须选已保存的采集源：预览接口按 source_id 取地址与绑定关系，
               * 手填地址没有 id，拿不到「哪些分类已绑定」，预览会误导。
               * 之前这里只检查手填地址——选下拉时它是空的，按钮永远是灰的。
               */
              disabled={busy || !status.enabled || sourceID === ''}
              onClick={() => setPreviewing(true)}
            >
              预览并采集
            </button>
          </div>
        </section>
      </div>

      {previewing && sourceID ? (
        <CollectPreviewModal
          sourceID={Number(sourceID)}
          sourceName={sources.find((s) => String(s.id) === sourceID)?.name ?? '采集源'}
          onClose={() => setPreviewing(false)}
          onCollect={(p, scope, ids, sourceTypeID) => void enqueue(p, scope, ids, sourceTypeID)}
          busy={busy}
        />
      ) : null}
    </>
  );
}
