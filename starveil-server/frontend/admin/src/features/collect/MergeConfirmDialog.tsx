/**
 * 合并确认弹窗：先 preflight 拿 fingerprint，运营确认主 vod 后再 apply。
 *
 * 流程：
 *   1. 打开弹窗 → 自动以第一个 vod 为主，调一次 preflight 拿 fingerprint；
 *   2. 运营切换主 vod → 重新 preflight（旧 fingerprint 作废）；
 *   3. 点"确认合并" → 带上最近一次 fingerprint 走 apply；
 *   4. 后端如果返回 4419 state_changed，提示"预览之后数据被改动，请重新生成预览"。
 *
 * request_id 在弹窗打开时生成一次，整段会话复用——保证后端能识别"这是同一次合并"，
 * 也方便审计按 request_id 串联 preflight 与 apply。
 */
import { useEffect, useMemo, useState } from 'react';
import { useToast } from '@/components/ui/Toast';
import { Modal } from '@/components/ui/Modal';
import {
  applyMerge,
  mergeErrorText,
  preflightMerge,
  type MergeCandidate,
} from './merge-api';

export function MergeConfirmDialog({
  candidate,
  operator,
  onClose,
  onMerged,
}: {
  candidate: MergeCandidate | null;
  /** 操作人：从会话取，后端审计要记 */
  operator: string;
  onClose: () => void;
  onMerged: () => void;
}) {
  const toast = useToast();
  const [targetVodId, setTargetVodId] = useState<number>(0);
  const [requestId, setRequestId] = useState<string>('');
  const [fingerprint, setFingerprint] = useState<string>('');
  const [previewLines, setPreviewLines] = useState<number>(0);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>('');

  const mergeIds = useMemo(
    () =>
      candidate
        ? candidate.vods.filter((v) => v.vod_id !== targetVodId).map((v) => v.vod_id)
        : [],
    [candidate, targetVodId],
  );

  // 打开弹窗：重置主 vod 与 request_id
  useEffect(() => {
    if (!candidate) return;
    const defaultTarget = candidate.vods[0]?.vod_id ?? 0;
    setTargetVodId((prev) =>
      prev && candidate.vods.some((v) => v.vod_id === prev) ? prev : defaultTarget,
    );
    setRequestId(crypto.randomUUID());
  }, [candidate]);

  // 切换主 vod / request_id 变化：重新 preflight
  useEffect(() => {
    if (!candidate || !targetVodId || !requestId) return;
    let cancelled = false;
    setFingerprint('');
    setError('');
    setBusy(true);
    preflightMerge({
      target_vod_id: targetVodId,
      merge_vod_ids: candidate.vods.filter((v) => v.vod_id !== targetVodId).map((v) => v.vod_id),
    })
      .then((plan) => {
        if (cancelled) return;
        setFingerprint(plan.fingerprint);
        setPreviewLines(plan.total_lines);
      })
      .catch((err) => {
        if (!cancelled) setError(mergeErrorText(err));
      })
      .finally(() => {
        if (!cancelled) setBusy(false);
      });
    return () => {
      cancelled = true;
    };
  }, [candidate, targetVodId, requestId]);

  if (!candidate) return null;

  async function handleApply() {
    if (!candidate || !fingerprint) return;
    setBusy(true);
    setError('');
    try {
      await applyMerge({
        target_vod_id: targetVodId,
        merge_vod_ids: mergeIds,
        fingerprint,
        request_id: requestId,
        operator,
      });
      toast.success('合并完成');
      onMerged();
      onClose();
    } catch (err) {
      setError(mergeErrorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal open onClose={onClose} title={`合并「${candidate.vod_name}」`}>
      <div className="space-y-4">
        <p className="text-sm text-fg2">
          把选中的 {candidate.vods.length} 条 vod 并成一张卡；保留主 vod 的用户数据，
          其余 vod 的播放线路会并到主 vod 下。
        </p>

        <div>
          <div className="text-xs font-semibold text-fg3">选择主 vod</div>
          <ul className="mt-2 space-y-2">
            {candidate.vods.map((v) => (
              <li key={v.vod_id}>
                <div className="flex cursor-pointer items-start gap-2 rounded-md border border-line p-2 hover:bg-tile2">
                  <input
                    type="radio"
                    id={`target-vod-${v.vod_id}`}
                    name="target-vod"
                    aria-label={`设为主 vod：${v.vod_name}`}
                    checked={targetVodId === v.vod_id}
                    onChange={() => setTargetVodId(v.vod_id)}
                    disabled={busy}
                  />
                  <label htmlFor={`target-vod-${v.vod_id}`} className="flex-1 cursor-pointer text-sm">
                    <span className="font-medium">{v.vod_name}</span>
                    <span className="ml-2 text-fg3">#{v.vod_id} · {v.source_site}</span>
                    <span className="block text-xs text-fg3">
                      {v.episodes} 集 · 收藏 {v.favorites} · 观看 {v.play_records}
                    </span>
                  </label>
                </div>
              </li>
            ))}
          </ul>
        </div>

        {fingerprint ? (
          <p className="text-xs text-fg3">
            预览：合并后共 {previewLines} 条线路；将合并 vod #{mergeIds.join(', #')}。
          </p>
        ) : null}
        {candidate.conflict_users > 0 ? (
          <p className="text-xs text-warn">
            提示：{candidate.conflict_users} 位用户在多条 vod 上都有数据，合并后归到主 vod。
          </p>
        ) : null}
        {error ? <p className="text-sm text-danger">{error}</p> : null}

        <div className="flex justify-end gap-2">
          <button type="button" className="btn btn-secondary" onClick={onClose} disabled={busy}>
            取消
          </button>
          <button
            type="button"
            className="btn btn-primary"
            onClick={() => void handleApply()}
            disabled={busy || !fingerprint}
          >
            确认合并
          </button>
        </div>
      </div>
    </Modal>
  );
}
