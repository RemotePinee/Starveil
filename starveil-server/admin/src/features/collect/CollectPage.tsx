import { useCallback, useEffect, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { Select } from '@/components/ui/Select';
import { CollectPreviewModal, type CollectScope } from './CollectPreviewModal';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { useAuthGuard } from '@/lib/auth-guard';
import { BindPanel } from './BindPanel';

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

type Status = { enabled: boolean; queued?: number; dead?: number; last?: LastJob };
type Source = { id: number; name: string; api_url: string; status: string };

/** 采集页：队列状态 + 入队 + 最近一次任务结果，全部走真接口。 */
export function CollectPage() {
  const [authed, setAuthed] = useState(true);
  const [status, setStatus] = useState<Status>({ enabled: false });
  const [sources, setSources] = useState<Source[]>([]);
  const [sourceID, setSourceID] = useState('');
  const [source, setSource] = useState('');
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [busy, setBusy] = useState(false);
  // 预览弹窗：选好源点「预览并采集」才打开，先把源站目录摊开
  const [previewing, setPreviewing] = useState(false);
  /* 首屏加载态：没有它的话列表初始 [] 会先渲染成空表，数据回来再突然填满 */
  const [, setLoading] = useState(true);

  const load = useCallback(async () => {
    try {
      // 采集历史搬到 /collect/logs 了，这里只要状态和采集源列表
      const [res, src] = await Promise.all([
        api.get<Status>('collect/status'),
        api.get<{ list: Source[] }>('collect/sources'),
      ]);
      setStatus(res);
      setSources(src.list ?? []);
      setAuthed(true);
    } catch (err) {
      if (err instanceof AuthError) setAuthed(false);
      else setError(errorText(err, '加载失败，请重试'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
    // 队列在处理中会变化，5 秒轮询一次；页面隐藏时停轮询省资源
    const timer = window.setInterval(() => {
      if (document.visibilityState === 'visible') void load();
    }, 5000);
    return () => window.clearInterval(timer);
  }, [load]);

  /*
   * 入队一次采集。
   *
   * scope 决定 recent_hours（苹果CMS 的 h 参数）：
   *   day  → 24   只采当天更新的
   *   week → 168  只采本周更新的
   *   all  → 0    不限制，按页数全量
   * 之前的表单只能填页数，等于永远全量；增量是采集最常用的场景，必须有。
   */
  async function enqueue(pagesArg: number, scope: CollectScope, ids?: number[]) {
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
      });
      setNotice(scope === 'all' ? '已入队，worker 会在后台处理' : '已入队（只采最近更新）');
      setPreviewing(false);
      await load();
    } catch (err) {
      setError(errorText(err, '入队失败，请重试'));
    } finally {
      setBusy(false);
    }
  }

  useAuthGuard(authed);

  return (
    <>
    <div className="flex min-h-0 flex-1 flex-col gap-0 overflow-hidden">
      {/* 上半：新建采集；下半：分类绑定（对齐苹果 CMS 的 bind.php）。
          队列明细与采集历史搬到了 /collect/logs，这里只做操作。 */}
      <div className="workbench with-side min-h-0 flex-1">
      <SplitHandle target="side" />

      <section className="pane">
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
                  ...sources.map((s) => ({ value: String(s.id), label: `${s.name}（${s.api_url}）` })),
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
                : '点「预览并采集」可以浏览源站目录、按关键字搜索，再选采当天 / 采本周 / 采全部。'}
            </p>

            {error ? <p className="rounded-chip bg-tomato px-2 py-1 text-xs text-ink">{error}</p> : null}
            {notice ? <p className="text-xs text-success">{notice}</p> : null}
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

      {/* 上下分隔：拖动调整「分类绑定」的高度，双击恢复默认 */}
      <SplitHandle target="bind" orientation="row" />
      <div
        /* grid 单格：卡片会被拉伸成整块，拖高度时卡片本身跟着变高，不会出现"卡片动了但高度不变" */
        className="grid w-full min-h-0"
        style={{ flex: '0 0 var(--sf-bind-h, auto)' }}
      >
        <BindPanel sourceID={sourceID} onSourceChange={setSourceID} />
      </div>
    </div>
      {previewing && sourceID ? (
        <CollectPreviewModal
          sourceID={Number(sourceID)}
          sourceName={sources.find((s) => String(s.id) === sourceID)?.name ?? '采集源'}
          onClose={() => setPreviewing(false)}
          onCollect={(p, scope, ids) => void enqueue(p, scope, ids)}
          busy={busy}
        />
      ) : null}
    </>
  );
}



