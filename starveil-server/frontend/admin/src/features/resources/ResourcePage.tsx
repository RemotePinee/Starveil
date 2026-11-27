import { useEffect, useState, type ReactNode } from 'react';
import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query';
import { DataTable } from '@/components/ui/DataTable';
import { buildColumns } from './resource-columns';
import { SplitHandle } from '@/components/ui/SplitHandle';
import { AuthError, api } from '@/lib/api';
import { errorText } from '@/lib/errors';
import { invalidateCategoriesCache } from '@/lib/use-categories';
import { useConfirm } from '@/components/ui/ConfirmDialog';
import { useAuthGuard } from '@/lib/auth-guard';
import { useDebouncedValue } from '@/lib/use-debounced';
import { RESOURCES, type ResourceConfig, type RowAction } from './schema';
import { ReviewBar } from './ReviewBar';
import { describeTestResult, testCollectSource } from './collect-test';
import { ResourceFormFields } from './ResourceFormFields';
import { ResourceDetail } from './ResourceDetail';
import { PagerFoot } from './PagerFoot';
import { ResourceToolbar } from './ResourceToolbar';
import {
  PAGE_SIZE,

  fetchRows,
  initialForm,
  isNumericColumn,
  isStrongColumn,
  renderTreeName,
  renderValue,
  searchEnabled,
  toBody,
  useTree,
  type Row,
} from './resource-utils';

/** 新建时的空表单；"加子类"会在此基础上带上 parent_id。 */
const EMPTY_FORM: Row = {};

/** 通用资源页：左侧表格 + 右侧编辑面板，全部走真接口。 */
export function ResourcePage({
  name,
  rowExtras,
}: {
  name: keyof typeof RESOURCES;
  /**
   * 行内追加动作：schema 是纯数据（.ts），放不了组件；
   * 页面专属的行编辑器（例如片库的「换分类」弹窗）从这里注入。
   * afterChange 会作废本资源的列表缓存，调用方保存成功后必须调一次。
   */
  rowExtras?: (row: Row, afterChange: () => void) => ReactNode;
}) {
  const confirm = useConfirm();
  const cfg = RESOURCES[name] as ResourceConfig;
  const queryClient = useQueryClient();
  const [authed, setAuthed] = useState(true);
  const [page, setPage] = useState(1);
  const [search, setSearch] = useState('');

  // 初值取 schema 的 filter.defaultValue（待审）：默认档只写在 schema 一处，不在这里重复
  const [status, setStatus] = useState(() => String(cfg.filter?.defaultValue ?? ''));
  // 输入到请求之间隔 300ms：每敲一个字打一次接口既费配额，也会出现响应乱序
  const keyword = useDebouncedValue(search.trim(), 300);
  const [form, setForm] = useState<Row>({});
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);
  /* 采集源「测试连通性」的进行态，与保存的 busy 分开：测试不改数据，不该锁保存 */
  const [testing, setTesting] = useState(false);
  const [detail, setDetail] = useState<Record<string, unknown> | null>(null);
  // 行内操作反馈：当前选中行、待确认删除的行、正在删除的行、成功提示
  const [selectedID, setSelectedID] = useState<string | null>(null);
  const [confirmID, setConfirmID] = useState<string | null>(null);
  const [busyID, setBusyID] = useState<string | null>(null);
  const [notice, setNotice] = useState('');
  // 批量审核：选中行的主键，以及请求进行中标记
  const [picked, setPicked] = useState<Set<string>>(new Set());
  const [batchBusy, setBatchBusy] = useState(false);

  const editable = !cfg.readonly;

  // 显式带上当前档位：空串（「全部」）由 fetchRows 跳过，不再回落到 defaultFilter
  const filterParam = cfg.filter ? { [cfg.filter.key]: status } : undefined;

  /*
   * 请求走 react-query：queryKey 里带关键字与页码，
   * 切换时旧请求的 AbortSignal 会被自动 abort，迟到的响应也不会覆盖新结果。
   */
  const query = useQuery({
    queryKey: ['resource', name, page, keyword, status],
    queryFn: ({ signal }) => fetchRows(cfg, { page, keyword, signal, filter: filterParam }),
    placeholderData: keepPreviousData,
  });

  useEffect(() => {
    if (query.error instanceof AuthError) setAuthed(false);
  }, [query.error]);

  // 换关键字回到第 1 页
  useEffect(() => {
    setPage(1);
  }, [keyword]);

  /*
   * 换页 / 换关键字后清空选择：「已选 N 项」必须与眼前这页的行对得上，
   * 否则批量动作会改到已经翻走、看不见的行。空集时返回原对象，省一次渲染。
   */
  useEffect(() => {
    setPicked((prev) => (prev.size === 0 ? prev : new Set()));
  }, [page, keyword]);

  /** 换筛选：同一帧里回到第 1 页并清空勾选（勾着的行可能已不在新结果里）。 */
  function changeFilter(next: string) {
    setStatus(next);
    setPage(1);
    setPicked(new Set());
  }

  useAuthGuard(authed);

  const rows = query.data?.list ?? [];
  const total = query.data?.total ?? 0;
  const loadError =
    query.error && !(query.error instanceof AuthError) ? errorText(query.error, '加载失败，请重试') : '';
  const shownError = error || loadError;

  /** invalidate 会把这一资源的缓存及跨页共享词典缓存一并作废。 */
  const reload = async () => {
    const tasks: Promise<unknown>[] = [queryClient.invalidateQueries({ queryKey: ['resource', name] })];
    if (name === 'categories' || name === 'content') tasks.push(invalidateCategoriesCache(queryClient));
    if (name === 'groups') tasks.push(queryClient.invalidateQueries({ queryKey: ['groups', 'roles'] }));
    if (name === 'sources') tasks.push(queryClient.invalidateQueries({ queryKey: ['collect', 'sources'] }));
    if (name === 'topics' || name === 'live' || name === 'content') {
      tasks.push(queryClient.invalidateQueries({ queryKey: ['compose'] }));
    }
    await Promise.all(tasks);
  };

  /* 采集源连通性测试：探测源站格式并回写 api_type（文案由 collect-test 生成） */
  async function testSource() {
    setTesting(true);
    setError('');
    setNotice('');
    try {
      const res = await testCollectSource(String(form.api_url ?? ''), String(form.collect_param ?? ''));
      setForm((prev) => ({ ...prev, api_type: String(res.apiType) }));
      setNotice(describeTestResult(res));
    } catch (err) {
      setError(errorText(err, '测试失败，请检查采集地址'));
    } finally {
      setTesting(false);
    }
  }

  async function save() {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await api.post(cfg.endpoint, toBody(cfg, form));
      setForm({});
      setSelectedID(null);
      setNotice('已保存');
      await reload();
    } catch (err) {
      setError(errorText(err, '保存失败，请重试'));
      /*
       * 保存被拒时把表单恢复成服务端的真实值。
       *
       * 否则界面会停在「改了但没生效」的状态：比如把唯一的注册默认组关掉，
       * 保存失败后开关仍显示关闭，运营会以为已经关掉了。
       * 重取列表比在客户端记「改前快照」可靠——服务端可能还改了别的字段。
       */
      if (selectedID) {
        const rows = await fetchRows(cfg, { page: 1, keyword: '' });
        const row = rows.list.find((r) => String(r[cfg.idKey]) === String(selectedID));
        if (row) setForm(row);
      }
    } finally {
      setBusy(false);
    }
  }

  /** 行内动作：POST 到配置的路径，成功后刷新列表。 */
  async function runRowAction(a: RowAction, row: Row) {
    // 二次确认走全局弹窗（原生 window.confirm 与后台视觉不一致）
    if (a.confirm && !(await confirm({ title: a.confirm, okText: a.label, danger: true }))) return;
    setError('');
    setNotice('');
    try {
      await api.post(a.path, await a.body(row));
      setNotice(`${a.label}成功`);
      await reload();
    } catch (err) {
      setError(errorText(err, `${a.label}失败，请重试`));
    }
  }

  /**
   * 批量审核：选中行的 id 走 /status 接口的批量形状 {ids,status}。
   *
   * 一律二次确认并报出条数——一次改多行，误点的代价比单行大。
   * 成功后清空选择再刷新：待审队列里处理过的行会直接消失。
   */
  async function runBatch(side: 'approve' | 'reject') {
    const review = cfg.review;
    if (!review) return;
    const target = review[side];
    // 主键统一转数字：后端 ids 是 []int64，字符串也能解，但别让 NaN 混进去
    const ids = [...picked].map(Number).filter(Number.isFinite);
    if (ids.length === 0) return;
    const ok = await confirm({ title: `把选中的 ${ids.length} 条${review.noun}标记为「${target.label}」？`, okText: target.label });
    if (!ok) return;
    setBatchBusy(true);
    setError('');
    setNotice('');
    try {
      const data = await api.post<{ applied?: number }>(review.path, { ids, status: target.status });
      setNotice(`${target.label}成功：${data.applied ?? ids.length} 条`);
      setPicked(new Set());
      await reload();
    } catch (err) {
      setError(errorText(err, `${target.label}失败，请重试`));
    } finally {
      setBatchBusy(false);
    }
  }

  /**
   * 批量删除：配了 batchDelete 的资源才有这个入口（目前是弹幕）。
   *
   * 与批量审核分开写：审核可以改回来，删除不可恢复，确认文案必须不同。
   * id 统一转数字再发，避免 NaN 混进 []int64。
   */
  async function runBatchDelete() {
    const del = cfg.batchDelete;
    if (!del) return;
    const ids = [...picked].map(Number).filter(Number.isFinite);
    if (ids.length === 0) return;
    const ok = await confirm({
      title: `永久删除选中的 ${ids.length} ${del.noun ?? cfg.review?.noun ?? '条记录'}？删除后不可恢复。`,
      okText: '永久删除',
      danger: true,
    });
    if (!ok) return;
    setBatchBusy(true);
    setError('');
    setNotice('');
    try {
      const data = await api.post<{ applied?: number }>(del.path, { ids });
      setNotice(`已删除：${data.applied ?? ids.length} 条`);
      setPicked(new Set());
      await reload();
    } catch (err) {
      setError(errorText(err, '删除失败，请重试'));
    } finally {
      setBatchBusy(false);
    }
  }
  async function remove(id: unknown, force = false) {
    const key = String(id);
    setBusyID(key);
    setError('');
    setNotice('');
    try {
      // force=1 是硬删除：分类下的影片与所有引用会被一起清掉。只有分类里确实有片、
      // 且用户已经点过第二次「确认删除」时才带这个参数。
      await api.del(`${cfg.endpoint}/${key}${force ? '?force=1' : ''}`);
      setNotice('已删除');
      setConfirmID(null);
      if (selectedID === key) {
        setForm({});
        setSelectedID(null);
      }
      await reload();
    } catch (err) {
      setError(errorText(err, '删除失败，请重试'));
    } finally {
      setBusyID(null);
    }
  }

  async function openDetail(id: string) {
    if (!cfg.detailPath) return;
    try {
      setDetail(await api.get<Record<string, unknown>>(`${cfg.detailPath}?id=${id}`));
    } catch (err) {
      setError(errorText(err, '详情加载失败，请重试'));
    }
  }

  // 层级列表：父在前、子紧随其后并标注深度（分类树）
  const ordered = useTree(rows, cfg.treeKey);
  const nameByID = new Map(ordered.map((n) => [String(n.row[cfg.idKey]), String(n.row.name ?? '')]));

  const pageSize = cfg.limit ?? PAGE_SIZE;
  const pageCount = Math.max(1, Math.ceil(total / pageSize));
  // 不分页资源的脚注：后端没有 wd 时连"不支持搜索"一起说清楚
  const noPageHint = `仅显示最近 ${cfg.limit ?? pageSize} 条${
    searchEnabled(cfg) ? '（接口不支持翻页）' : '（接口不支持翻页与搜索）'
  }`;

  /*
   * total 变小（删掉末页最后一条、或筛选后只剩一页）时页码可能越过末页，
   * 回落到最后一页，否则会停在一张空表上。只在 data 到手后判断：
   * 切页那一帧新 queryKey 还没有 data，此时把页码当越界会直接弹回第 1 页。
   */
  useEffect(() => {
    if (query.data && page > pageCount) setPage(pageCount);
  }, [query.data, page, pageCount]);

  /* 首屏直接渲染：骨架屏会在数据到达时抖动，已移除 */

  return (
    <div className={`workbench${editable ? ' with-side' : ''}`}>
      <section className="pane">
        <ResourceToolbar
          cfg={cfg}
          total={total}
          error={shownError}
          notice={notice}
          search={search}
          onSearch={setSearch}
          filterValue={status}
          onFilterChange={changeFilter}
          onNew={() => {
            setDetail(null);
            // 初值带上 schema 的默认（下拉第一项 / 开关关），
            // 否则没点过的 select 会以空串提交，后端直接判"非法状态"
            setForm(initialForm(cfg));
          }}
        />

        {/* 勾选后才出现：审核队列要能一把刷掉一批，而不是逐行点 */}
        {(cfg.review || cfg.batchDelete) && picked.size > 0 ? (
          <ReviewBar
            count={picked.size}
            approve={cfg.review?.approve.label}
            reject={cfg.review?.reject.label}
            busy={batchBusy}
            onApprove={cfg.review ? () => void runBatch('approve') : undefined}
            onReject={cfg.review ? () => void runBatch('reject') : undefined}
            // 只有配了 batchDelete 的资源才画「批量删除」
            onDelete={cfg.batchDelete ? () => void runBatchDelete() : undefined}
          />
        ) : null}

        <div className="pane-body">
          <DataTable
            idKey={cfg.idKey}
            selectable={cfg.review || cfg.batchDelete ? { selected: picked, onChange: setPicked } : undefined}
            rows={ordered.map((n) => ({ ...n.row, __depth: n.depth })) as Record<string, unknown>[]}
            loading={query.isPending}
            columns={buildColumns(cfg.columns, {
              treeKey: cfg.treeKey,
              nameByID,
              renderTreeName,
              isNumeric: isNumericColumn,
              isStrong: isStrongColumn,
            })}
            actions={(row) => {
              const acts = cfg.rowActions?.filter((a) => !a.when || a.when(row)) ?? [];
              return (
                // 间距只由这一个 gap 决定：之前混用 mr-1 / ml-1 / 不写 margin，
                // 审核动作与「编辑 / 删除」之间会多出一道缝，看着像两组。
                <span className="inline-flex items-center gap-1">
                  {cfg.rowActions && acts.length === 0 ? (
                    <span className="row-act-muted">—</span>
                  ) : null}
                  {acts.map((a) => (
                    <button
                      key={a.label}
                      type="button"
                      className={`row-act${a.danger ? ' row-act-danger' : ''}`}

                      onClick={() => void runRowAction(a, row)}
                    >
                      {a.label}
                    </button>
                  ))}
                  {/* 页面注入的行内编辑器（片库换分类）：和普通动作同一列，排在详情前 */}
                  {rowExtras?.(row, () => void reload())}
                  {cfg.detailPath ? (
                    <button
                      type="button"
                      className="row-act"
                      onClick={() => void openDetail(String(row[cfg.idKey]))}
                    >
                      详情
                    </button>
                  ) : null}
                  {editable ? (
                    <>
                      {cfg.treeKey && Number(row.__depth ?? 0) === 0 ? (
                        <button
                          type="button"
                          className="row-act"

                          onClick={() => {
                            setForm({ ...EMPTY_FORM, [cfg.treeKey as string]: row[cfg.idKey] });
                            setSelectedID(null);
                            setNotice(`正在为「${String(row.name ?? '')}」新建子类`);
                          }}
                        >
                          加子类
                        </button>
                      ) : null}
                      <button
                        type="button"
                        aria-pressed={selectedID === String(row[cfg.idKey])}
                        className="row-act aria-pressed:bg-tile2 aria-pressed:text-fg"

                        onClick={() => {
                          // 详情和编辑共用右侧一栏：不先关详情，点编辑看着像没反应。
                          setDetail(null);
                          setForm(row);
                          setSelectedID(String(row[cfg.idKey]));
                          setNotice(`正在编辑「${String(row.name ?? '')}」`);
                        }}
                      >
                        编辑
                      </button>
                      {confirmID === String(row[cfg.idKey]) ? (
                        <button
                          type="button"
                          className="rounded-chip bg-tomato px-2 py-1 text-xs font-semibold text-ink"

                          disabled={busyID === String(row[cfg.idKey])}
                          onClick={() => void remove(row[cfg.idKey], Number(row.vod_count ?? 0) > 0)}
                          onBlur={() => setConfirmID(null)}
                        >
                          {busyID === String(row[cfg.idKey]) ? '删除中…' : '确认删除'}
                        </button>
                      ) : (
                        <button
                          type="button"
                          className="row-act row-act-danger"

                          onClick={() => {
                            const count = Number(row.vod_count ?? 0);
                            setConfirmID(String(row[cfg.idKey]));
                            setNotice(
                              count > 0
                                ? `该分类下还有 ${count} 部影片，再点「确认删除」会连这些影片的数据一起删掉，不可恢复`
                                : '再点一次「确认删除」才会删除',
                            );
                          }}
                        >
                          删除
                        </button>
                      )}
                    </>
                  ) : null}
                </span>
              );
            }}
          />
        </div>

        <PagerFoot
          paged={Boolean(cfg.paged)}
          page={page}
          pageCount={pageCount}
          noPageHint={noPageHint}
          onPrev={() => setPage((p) => Math.max(1, p - 1))}
          onNext={() => setPage((p) => p + 1)}
        />
      </section>

      {editable ? <SplitHandle target="side" /> : null}

      {detail ? (
        <ResourceDetail detail={detail} onClose={() => setDetail(null)} renderValue={renderValue} />
      ) : editable ? (
        <section className="pane">
          <div className="pane-head">
            <h3 className="text-sm font-semibold text-fg">{form[cfg.idKey] ? '编辑' : '新增'}</h3>
            {selectedID ? (
              <span className="truncate text-xs text-fg3">
                当前：{String(form.name ?? form.title ?? `#${selectedID}`)}
              </span>
            ) : null}
          </div>
          <div className="pane-body">
            <ResourceFormFields
              fields={cfg.fields}
              values={form}
              onChange={(key, value) => setForm((prev) => ({ ...prev, [key]: value }))}
            />
          </div>
          <div className="pane-foot">
            <button type="button" className="btn btn-ghost" onClick={() => setForm({})}>
              清空
            </button>
            {/* 采集源专用：探测源站格式，回包里的 api_type 自动写进表单 */}
            {cfg.endpoint === 'collect/sources' ? (
              <button
                type="button"
                className="btn btn-ghost"
                disabled={testing || !form.api_url}
                onClick={() => void testSource()}
              >
                {testing ? '测试中…' : '测试连通性'}
              </button>
            ) : null}
            <span className="flex-1" />
            <button type="button" className="btn btn-primary" disabled={busy} onClick={() => void save()}>
              {busy ? '保存中…' : '保存'}
            </button>
          </div>
        </section>
      ) : null}
    </div>
  );
}
