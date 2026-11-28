/**
 * 多源同剧归并审核页。
 *
 * 布局：
 *   顶部 Tab：跨源多卡组 / 同源别名 / 合并审计
 *   每 Tab 一张表，操作触发 MergeConfirmDialog 或撤销确认。
 *
 * 不在 CollectPage 里加：那页已经是「采集操作 + 分类绑定」两块，
 * 塞第三块会把页面拉成三栏、运营不知道该先看哪。
 */
import { useEffect, useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useSearch } from '@tanstack/react-router';
import { useToast } from '@/components/ui/Toast';
import { useConfirm } from '@/components/ui/ConfirmDialog';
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
  type AliasRow,
  type MergeAudit,
  type MergeCandidate,
} from './merge-api';
import { MergeCandidateList } from './MergeCandidateList';
import { DuplicateAliasList } from './DuplicateAliasList';
import { MergeAuditList } from './MergeAuditList';
import { MergeConfirmDialog } from './MergeConfirmDialog';

type TabKey = 'cross' | 'same' | 'audit';

export function MergeReviewPage() {
  const queryClient = useQueryClient();
  const toast = useToast();
  const confirm = useConfirm();
  const search = useSearch({ strict: false }) as { vod_id?: number; tab?: TabKey };
  const [authed, setAuthed] = useState(true);
  const [tab, setTab] = useState<TabKey>(search.tab ?? 'cross');
  const [merging, setMerging] = useState<MergeCandidate | null>(null);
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
    queryKey: mergeKeys.candidates('cross'),
    queryFn: () => fetchMergeCandidates('cross'),
    enabled: tab === 'cross',
  });
  const sameQuery = useQuery({
    // 同源别名 = 主 vod 视角拉一次全量。这里 vod_id 取片库跳过来时的过滤参数；
    // 没传就拉空集让运营先选片（后续如需全量列表，后端补 list-all 接口）。
    queryKey: mergeKeys.aliases(search.vod_id ?? 0),
    queryFn: () => fetchAliases(search.vod_id ?? 0),
    enabled: tab === 'same' && Boolean(search.vod_id),
  });
  const auditQuery = useQuery({
    queryKey: mergeKeys.audits(),
    queryFn: fetchMergeAudits,
    enabled: tab === 'audit',
  });

  // 任一查询报 AuthError 都视为掉线
  useEffect(() => {
    const err = crossQuery.error ?? sameQuery.error ?? auditQuery.error;
    if (!err) return;
    if (err instanceof AuthError) setAuthed(false);
    else setError(errorText(err, '加载失败'));
  }, [crossQuery.error, sameQuery.error, auditQuery.error]);

  async function handleUndoAlias(row: AliasRow) {
    const ok = await confirm({
      title: `撤销别名 #${row.alias_vod_id}？`,
      body: `撤销后「${row.alias_name}」会重新成为独立条目出现在列表里。`,
      okText: '撤销',
      danger: true,
    });
    if (!ok) return;
    setBusy(true);
    try {
      // 别名与合并共用拆分接口，后端按 alias_vod_id 找审计
      await postMergeSplit(`alias:${row.alias_vod_id}`);
      toast.success('别名已撤销');
      void queryClient.invalidateQueries({ queryKey: mergeKeys.aliases(search.vod_id ?? 0) });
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
      await postMergeSplit(row.merge_id);
      toast.success('已撤销拆分');
      void queryClient.invalidateQueries({ queryKey: mergeKeys.audits() });
      void queryClient.invalidateQueries({ queryKey: mergeKeys.candidates('cross') });
    } catch (err) {
      setError(mergeErrorText(err));
    } finally {
      setBusy(false);
    }
  }

  function handleMerged() {
    void queryClient.invalidateQueries({ queryKey: mergeKeys.candidates('cross') });
    void queryClient.invalidateQueries({ queryKey: mergeKeys.audits() });
  }

  return (
    <div className="page">
      <header className="page-head">
        <h1 className="page-title">多源同剧归并</h1>
        <p className="page-sub">跨源合并 · 同源别名 · 合并审计</p>
      </header>

      <div className="flex gap-1 border-b border-line">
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
            onClick={() => setTab(t.key)}
            className={`px-4 py-2 text-sm font-medium ${
              tab === t.key ? 'border-b-2 border-lime text-fg' : 'text-fg3 hover:text-fg'
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>

      <div className="mt-4">
        {tab === 'cross' ? (
          <MergeCandidateList
            rows={crossQuery.data?.list ?? []}
            loading={crossQuery.isLoading}
            onMerge={setMerging}
          />
        ) : null}
        {tab === 'same' ? (
          search.vod_id ? (
            <DuplicateAliasList
              rows={sameQuery.data?.list ?? []}
              loading={sameQuery.isLoading}
              busy={busy}
              onUndo={(row) => void handleUndoAlias(row)}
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

      <MergeConfirmDialog
        candidate={merging}
        onClose={() => setMerging(null)}
        onMerged={handleMerged}
      />
    </div>
  );
}
