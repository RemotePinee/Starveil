/**
 * 候选驳回理由弹窗。
 *
 * 后端 reason 必填，所以这里做空值校验：空白直接不允许提交，
 * 避免后端再回一次 400 让运营觉得"系统出错"。
 */
import { useEffect, useState } from 'react';
import { Modal } from '@/components/ui/Modal';
import { mergeErrorText, rejectCandidate, type MergeCandidate } from './merge-api';
import { useToast } from '@/components/ui/Toast';

export function RejectCandidateDialog({
  candidate,
  operator,
  onClose,
  onRejected,
}: {
  candidate: MergeCandidate | null;
  operator: string;
  onClose: () => void;
  onRejected: () => void;
}) {
  const toast = useToast();
  const [reason, setReason] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');

  useEffect(() => {
    if (candidate) {
      setReason('');
      setError('');
    }
  }, [candidate]);

  if (!candidate) return null;

  async function handleSubmit() {
    if (!candidate) return;
    const trimmed = reason.trim();
    if (!trimmed) {
      setError('驳回理由必填');
      return;
    }
    setBusy(true);
    setError('');
    try {
      await rejectCandidate({ id: candidate.group_id, reason: trimmed, operator });
      toast.success('已驳回');
      onRejected();
      onClose();
    } catch (err) {
      setError(mergeErrorText(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Modal open onClose={onClose} title={`驳回「${candidate.vod_name}」候选`}>
      <div className="space-y-4">
        <p className="text-sm text-fg2">
          驳回后这组候选不再出现在待处理列表，可在「已驳回」筛选里找到。理由会落审计。
        </p>
        <div>
          <label htmlFor="reject-reason" className="text-xs font-semibold text-fg3">
            驳回理由
          </label>
          <textarea
            id="reject-reason"
            className="mt-1 w-full rounded-md border border-line bg-tile p-2 text-sm"
            rows={3}
            maxLength={200}
            placeholder="例：非同部影片，标题相似但年份与集数都对不上"
            value={reason}
            onChange={(e) => setReason(e.target.value)}
            disabled={busy}
          />
        </div>
        {error ? <p className="text-sm text-danger">{error}</p> : null}
        <div className="flex justify-end gap-2">
          <button type="button" className="btn btn-secondary" onClick={onClose} disabled={busy}>
            取消
          </button>
          <button
            type="button"
            className="btn btn-danger"
            onClick={() => void handleSubmit()}
            disabled={busy || !reason.trim()}
          >
            确认驳回
          </button>
        </div>
      </div>
    </Modal>
  );
}
