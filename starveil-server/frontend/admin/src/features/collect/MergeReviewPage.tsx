/**
 * 多源同剧归并审核页。
 *
 * 布局：
 *   顶部 Tab：跨源多卡组 / 同源别名 / 合并审计
 *   跨源多卡：状态筛选 + 分页 + 合并/驳回；
 *   同源别名：从片库跳进来（带 vod_id）时按主 vod 过滤；
 *   合并审计：合并/撤销拆分记录。
 *
 * operator 字段后端要落审计：当前 admin 没有 whoami 接口，先用常量 'admin'，
 * 等后端在 session 接口补 username 后再切。
 */
import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useSearch } from '@tanstack/react-router';
import { useToast } from '@/components/ui/Toast';
import { useConfirm } from '@/components/ui/ConfirmDialog';
import { Select } from '@/components/ui/Select';
import { useAuthGuard } from '@/lib/auth-guard';
import { AuthError } from '@/lib/api';
import { errorText } from '@/lib/errors';
import {
  fetchAliases,
  fetchMergeAudits,
  fetchMergeCandidates,
  mergeErrorText,
  mergeKeys,
  postMergeSplit,
  undoAlias,
  type AliasRow,
  type CandidateStatus,
  type MergeAudit,
  type MergeCandidate,
} from './merge-api';
import { MergeCandidateList } from './MergeCandidateList';
import { DuplicateAliasList } from './DuplicateAliasList';
import { MergeAuditList } from './MergeAuditList';
import { MergeConfirmDialog } from './MergeConfirmDialog';
import { RejectCandidateDialog } from './RejectCandidateDialog';
import { AliasUndoDialog } from './AliasUndoDialog';

type TabKey = 'cross' | 'same' | 'audit';

const PAGE_SIZE = 20;

export function MergeReviewPage() {
  const queryClient = useQueryClient();
  const toast = useToast();
  const confirm = useConfirm();
  const search = useSearch({ strict: false }) as { vod_id?: number; tab?: TabKey };
  const [authed, setAuthed] = useState(true);
  const [tab, setTab] = useState<TabKey>(search.tab ?? 'cross');
  const [status, setStatus] = useState<CandidateStatus | ''>('pending');
  const [page, setPage] = useState(1);
  const [merging, setMerging] = useState<MergeCandidate | null>(null);
  const [rejecting, setRejecting] = useState<MergeCandidate | null>(null);
  const [undoingAlias, setUndoingAlias] = useState<AliasRow | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useAuthGuard(authed);

  useEffect(() => {
    if (error) {
      toast.error(error);
      setError('');
    }
  }, [error, toast]);

  const crossQuery = useQuery({
    queryKey: mergeKeys.candidates('cross', status, page),
    queryFn: () => fetchMergeCandidates({ kind: 'cross', status, page, limit: PAGE_SIZE }),
    enabled: tab === 'cross',
  });
  const sameQuery = useQuery({
    queryKey: mergeKeys.aliases(search.vod_id ?? 0, 0, page),
    queryFn: () =>
      fetchAliases({ primary_vod_id: search.vod_id ?? 0, page, limit: PAGE_SIZE }),
    enabled: tab === 'same' && Boolean(search.vod_id),
  });
  const auditQuery = useQuery({
    queryKey: mergeKeys.audits(),
    queryFn: fetchMergeAudits,
    enabled: tab === 'audit',
  });

  useEffect(() => {
    const err = crossQuery.error ?? sameQuery.error ?? auditQuery.error;
    if (!err) return;
    if (err instanceof AuthError) setAuthed(false);
    else setError(errorText(err, '加载失败'));
  }, [crossQuery.error, sameQuery.error, auditQuery.error]);

  async function handleUndoAlias(row: AliasRow, mode: 'promote' | 'new_vod') {
    setBusy(true);
    try {
      await undoAlias({
        source_site_id: row.source_site_id,
        source_vod_id: row.source_vod_id,
        mode,
      });
      toast.success(mode === 'promote' ? '别名已提升为独立条目' : '已标记为不同作品，等下一轮采集补集');
      void queryClient.invalidateQueries({
        queryKey: mergeKeys.aliases(search.vod_id ?? 0, 0, page),
      });
    } catch (err) {
      setError(mergeErrorText(err));
    } finally {
      setBusy(false);
    }
  }

  async function handleUndoMerge(row: MergeAudit) {
    const ok = await confirm({
      title: `撤销这次合并？`,
      body:
        `只还原作品结构：从主 vod「${row.target_name}」拆出 ${row.merged_vod_ids.length} 条 vod，` +
        `线路、剧集与源绑定按合并前归档回源；收藏、观看进度、解锁、弹幕保留在主 vod 上，不会随迁。`,
      okText: '撤销拆分',
      danger: true,
    });
    if (!ok) return;
    setBusy(true);
    try {
      await postMergeSplit({ merge_id: row.merge_id });
      toast.success('已撤销拆分');
      void queryClient.invalidateQueries({ queryKey: mergeKeys.audits() });
      void queryClient.invalidateQueries({ queryKey: mergeKeys.all });
    } catch (err) {
      setError(mergeErrorText(err));
    } finally {
      setBusy(false);
    }
  }

  function handleMerged() {
    void queryClient.invalidateQueries({ queryKey: mergeKeys.all });
  }

  const crossTotal = crossQuery.data?.total ?? 0;
  const crossPages = Math.max(1, Math.ceil(crossTotal / PAGE_SIZE));

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-3 overflow-hidden">
      <section className="pane min-h-0">
        <div className="pane-head">
          <h2 className="text-sm font-semibold text-fg">多源同剧归并</h2>
          <span className="text-xs text-fg3">跨源合并 · 同源别名 · 合并审计</span>
          <span className="flex-1" />
          {/*
            右侧筛选区固定占位：切到「同源别名」「合并审计」时下拉与计数隐藏但保留位置，
            用 visibility 而不是条件渲染，避免 pane-head 高度塌下来。
          */}
          <div
            className={`flex items-center gap-3 ${tab === 'cross' ? '' : 'invisible'}`}
            aria-hidden={tab !== 'cross'}
          >
            <Select
              ariaLabel="候选状态"
              value={status}
              onChange={(v) => {
                setStatus(v as CandidateStatus | '');
                setPage(1);
              }}
              options={[
                { value: 'pending', label: '待处理' },
                { value: 'merged', label: '已合并' },
                { value: 'rejected', label: '已驳回' },
                { value: '', label: '全部' },
              ]}
              className="w-32"
            />
            <span className="text-xs text-fg3">共 {crossTotal} 组</span>
          </div>
        </div>

        <div className="flex gap-1 border-b border-line px-3">
          {(
            [
              { key: 'cross', label: '跨源多卡组' },
              { key: 'same', label: '同源别名' },
              { key: 'audit', label: '合并审计' },
            ] as Array<{ key: TabKey; label: string }>
          ).map((t) => (
            <button
              key={t.key}
              type="button"
              onClick={() => {
                setTab(t.key);
                setPage(1);
              }}
              className={`px-4 py-2 text-sm font-medium ${
                tab === t.key ? 'border-b-2 border-lime text-fg' : 'text-fg3 hover:text-fg'
              }`}
            >
              {t.label}
            </button>
          ))}
        </div>

        <div className="pane-body">
          {tab === 'cross' ? (
            <>
              <MergeCandidateList
                rows={crossQuery.data?.list ?? []}
                loading={crossQuery.isLoading}
                busy={busy}
                onMerge={setMerging}
                onReject={setRejecting}
              />
              {crossPages > 1 ? (
                <div className="mt-3 flex items-center justify-end gap-2 px-4 pb-3 text-xs text-fg3">
                  <button
                    type="button"
                    className="btn btn-secondary btn-sm"
                    disabled={page <= 1}
                    onClick={() => setPage((p) => Math.max(1, p - 1))}
                  >
                    上一页
                  </button>
                  <span>
                    {page} / {crossPages}
                  </span>
                  <button
                    type="button"
                    className="btn btn-secondary btn-sm"
                    disabled={page >= crossPages}
                    onClick={() => setPage((p) => Math.min(crossPages, p + 1))}
                  >
                    下一页
                  </button>
                </div>
              ) : null}
            </>
          ) : null}
          {tab === 'same' ? (
            search.vod_id ? (
              <DuplicateAliasList
                rows={sameQuery.data?.list ?? []}
                loading={sameQuery.isLoading}
                busy={busy}
                onUndo={setUndoingAlias}
              />
            ) : (
              <p className="p-8 text-center text-sm text-fg3">
                从片库列表点「查看来源」跳到本页，会带上 vod_id 过滤。
              </p>
            )
          ) : null}
          {tab === 'audit' ? (
            <MergeAuditList
              rows={auditQuery.data?.list ?? []}
              loading={auditQuery.isLoading}
              busy={busy}
              onUndo={(row) => void handleUndoMerge(row)}
            />
          ) : null}
        </div>
      </section>

      <MergeConfirmDialog
        candidate={merging}
        onClose={() => setMerging(null)}
        onMerged={handleMerged}
      />
      <RejectCandidateDialog
        candidate={rejecting}
        onClose={() => setRejecting(null)}
        onRejected={handleMerged}
      />
      <AliasUndoDialog
        row={undoingAlias}
        busy={busy}
        onClose={() => setUndoingAlias(null)}
        onConfirm={(mode) => {
          if (undoingAlias) void handleUndoAlias(undoingAlias, mode);
          setUndoingAlias(null);
        }}
      />
    </div>
  );
}
