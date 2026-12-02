import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, CalendarCheck, Copy, Gift, ShareNetwork } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { sessionKeys } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { ErrorState } from '@/shared/ui/States';
import { PageHeader } from '@/shared/ui/PageHeader';
import { buttonClass } from '@/shared/ui/Button';
import { claimShare, claimTask, fetchShareInfo, fetchSignState, fetchTasks, signToday } from './api';

async function copyToClipboard(text: string): Promise<boolean> {
  if (!text) return false;
  if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // HTTP/非安全上下文下回落到传统选区复制
    }
  }
  if (typeof document === 'undefined') return false;
  const textarea = document.createElement('textarea');
  textarea.value = text;
  textarea.setAttribute('readonly', '');
  textarea.className = 'fixed opacity-0 pointer-events-none';
  document.body.appendChild(textarea);
  textarea.select();
  let ok = false;
  try {
    ok = document.execCommand('copy');
  } catch {
    ok = false;
  }
  document.body.removeChild(textarea);
  return ok;
}

export function PointsPage() {
  const queryClient = useQueryClient();
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const [shareFeedback, setShareFeedback] = useState('');
  const sign = useQuery({ queryKey: ['points', 'sign'], queryFn: fetchSignState, staleTime: 30 * 1000, retry: 1 });
  const tasks = useQuery({ queryKey: ['points', 'tasks'], queryFn: fetchTasks, staleTime: 30 * 1000, retry: 1 });
  const share = useQuery({ queryKey: ['points', 'share'], queryFn: fetchShareInfo, staleTime: 5 * 60 * 1000, retry: 1 });

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ['points'] });
    void queryClient.invalidateQueries({ queryKey: sessionKeys.me() });
  };
  const onError = (err: unknown) => setError(err instanceof ApiError ? err.message : '操作失败，请稍后重试');

  const signTask = (tasks.data?.list ?? []).find((item) => item.title.includes('签到') && item.points > 0);
  const shareTask = (tasks.data?.list ?? []).find((item) => item.title.includes('分享'));
  const directSignPoints = sign.data?.sign_points ?? 0;
  const shareUrl =
    share.data?.share_url?.trim() || (typeof window !== 'undefined' ? window.location.origin : '');
  const shareTitle = share.data?.share_title?.trim() || '推荐你来看看这个影视站';
  const shareDesc = share.data?.share_description?.trim() || '';

  const signMutation = useMutation({
    mutationFn: () => {
      const wasSigned = Boolean(sign.data?.signed);
      return signToday().then((data) => ({ ...data, wasSigned }));
    },
    onSuccess: (data) => {
      const score = Number(data.score);
      if (score > 0) {
        setNotice(`签到成功，获得 ${data.score} 积分`);
      } else if (data.wasSigned) {
        setNotice('今天已经签到过了');
      } else {
        setNotice('今日签到成功，可领取下方签到任务奖励');
      }
      setError('');
      refresh();
    },
    onError,
  });
  const taskMutation = useMutation({
    mutationFn: claimTask,
    onSuccess: (data) => {
      setNotice(`领取成功，获得 ${data.score} 积分`);
      setError('');
      refresh();
    },
    onError,
  });
  const shareMutation = useMutation({
    mutationFn: async (via: 'native' | 'copy') => {
      const wasShared = shareTask?.done === 1;
      const res = await claimShare();
      return { ...res, via, wasShared };
    },
    onSuccess: (data) => {
      const score = Number(data.score);
      const actionLabel = data.via === 'native' ? '已完成系统分享' : '已复制分享链接';
      const msg =
        score > 0
          ? `${actionLabel}，获得 +${data.score} 分享积分`
          : data.wasShared
            ? `${actionLabel}，今日分享已记录`
            : `${actionLabel}，今日分享任务已达标，可在上方点击领取`;
      setShareFeedback(msg);
      setNotice(msg);
      setError('');
      refresh();
    },
    onError: (err) => {
      const msg = err instanceof ApiError ? err.message : '分享记录失败，请稍后重试';
      setShareFeedback(msg);
      onError(err);
    },
  });

  async function handleShareAction() {
    setError('');
    setShareFeedback('');
    if (typeof navigator !== 'undefined' && typeof navigator.share === 'function') {
      try {
        await navigator.share({
          title: shareTitle,
          text: shareDesc || shareTitle,
          url: shareUrl,
        });
        shareMutation.mutate('native');
        return;
      } catch (err) {
        if (err instanceof DOMException && err.name === 'AbortError') {
          setShareFeedback('已取消分享');
          return;
        }
        // 系统分享面板不可用时回落到复制推广文案与链接
      }
    }
    const shareText = `${shareTitle}${shareDesc ? ` - ${shareDesc}` : ''} ${shareUrl}`.trim();
    const copied = await copyToClipboard(shareText);
    if (!copied) {
      setShareFeedback('当前浏览器限制自动复制，请手动复制下方链接发送给好友');
      return;
    }
    shareMutation.mutate('copy');
  }

  async function handleCopyShareLink() {
    const copied = await copyToClipboard(shareUrl);
    const msg = copied ? '已复制分享链接' : '复制失败，请手动选中上方链接';
    setShareFeedback(msg);
    setNotice(msg);
  }

  return (
    <AuthGate title="登录后查看积分" hint="签到、任务与分享奖励都跟账号绑定。">
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <Link
            to="/me"
            className="mb-8 inline-flex items-center gap-1.5 text-micro text-secondary transition-colors hover:text-primary"
          >
            <ArrowLeft className="size-3.5" aria-hidden />
            个人中心
          </Link>
          <PageHeader title="积分" lead="签到、任务与分享，积分可以用来解锁单集或兑换会员。" />

          <section className="relative isolate mt-10 overflow-hidden rounded-panel bg-surface p-7 md:p-9">
            <div
              aria-hidden
              className="absolute inset-0 -z-10 bg-[radial-gradient(ellipse_at_82%_10%,var(--color-accent-soft),transparent_54%)]"
            />
            <div className="flex flex-wrap items-end justify-between gap-6">
              <div>
                <p className="text-body font-semibold text-primary">积分余额</p>
                <p className="mt-4 font-display text-[clamp(52px,8vw,88px)] leading-none text-primary">
                  {sign.data?.points ?? '—'}
                </p>
                <p className="mt-3 text-micro text-secondary">
                  {sign.data?.signed
                    ? directSignPoints > 0
                      ? `今日已签到，签到奖励 ${directSignPoints} 积分`
                      : '今日已签到'
                    : directSignPoints > 0
                      ? `签到可得 ${directSignPoints} 积分`
                      : signTask
                        ? `今日签到可完成任务（+${signTask.points} 积分）`
                        : '签到直领积分暂未开启（可在后台积分与任务设置）'}
                </p>
              </div>
              <button
                type="button"
                disabled={signMutation.isPending || Boolean(sign.data?.signed)}
                onClick={() => {
                  setError('');
                  signMutation.mutate();
                }}
                className={buttonClass('primary', 'lg')}
              >
                <CalendarCheck className="size-4" aria-hidden />
                {sign.data?.signed ? '已签到' : signMutation.isPending ? '签到中…' : '每日签到'}
              </button>
            </div>
          </section>

          {error ? <p className="mt-5 rounded-control bg-danger/10 px-3.5 py-2.5 text-kicker text-danger">{error}</p> : null}
          {notice ? <p className="mt-5 rounded-control bg-accent-soft px-3.5 py-2.5 text-kicker text-accent">{notice}</p> : null}

          <section className="mt-12">
            <div className="flex items-baseline justify-between gap-4">
              <h2 className="display-title flex items-center gap-2.5 text-heading text-primary">
                <Gift className="size-5 text-gold" aria-hidden />
                今日任务
              </h2>
              <span className="text-micro text-tertiary">{tasks.data?.list.length ?? 0} 个任务</span>
            </div>
            {tasks.isError ? (
              <div className="mt-5">
                <ErrorState message="任务加载失败" onRetry={() => void tasks.refetch()} />
              </div>
            ) : null}
            <div className="mt-5 flex flex-col gap-2.5">
              {(tasks.data?.list ?? []).map((task) => {
                const claimable = task.done === 1 && task.claimed === 0;
                return (
                  <article key={task.key} className="rounded-card bg-surface p-5">
                    <div className="flex flex-wrap items-center gap-4">
                      <div className="min-w-0 flex-1">
                        <p className="text-body font-medium text-primary">{task.title}</p>
                        <p className="mt-1 text-micro text-tertiary">
                          {task.progress} / {task.target || '—'} · 奖励 {task.points} 积分
                        </p>
                      </div>
                      <button
                        type="button"
                        disabled={!claimable || taskMutation.isPending}
                        onClick={() => {
                          setError('');
                          taskMutation.mutate(task.key);
                        }}
                        className={buttonClass(claimable ? 'primary' : 'secondary', 'sm')}
                      >
                        {task.claimed ? '已领取' : claimable ? '领取' : '未完成'}
                      </button>
                    </div>
                    <div className="mt-4 h-1 overflow-hidden rounded-pill bg-raised">
                      <div
                        className="h-full rounded-pill bg-accent transition-[width] duration-500"
                        style={{
                          width: `${Math.min(100, task.target > 0 ? Math.round((task.progress / task.target) * 100) : 0)}%`,
                        }}
                      />
                    </div>
                  </article>
                );
              })}
            </div>
          </section>

          <section className="mt-10 rounded-panel bg-surface p-6 md:p-7">
            <h2 className="display-title flex items-center gap-2.5 text-title text-primary">
              <ShareNetwork className="size-5 text-accent" aria-hidden />
              分享奖励
            </h2>
            <p className="mt-3 text-body leading-6 text-secondary">
              {share.data?.share_title || '把站点分享给朋友'}，每天首次分享可得积分。
            </p>
            {shareUrl ? (
              <div className="mt-4 flex items-center justify-between gap-3 rounded-control bg-raised px-3.5 py-2.5">
                <span className="min-w-0 truncate font-mono text-micro text-secondary">{shareUrl}</span>
                <button
                  type="button"
                  onClick={() => void handleCopyShareLink()}
                  className="inline-flex shrink-0 cursor-pointer items-center gap-1 text-micro text-accent transition-opacity hover:opacity-80"
                >
                  <Copy className="size-3.5" aria-hidden />
                  复制
                </button>
              </div>
            ) : null}
            <div className="mt-5 flex flex-wrap gap-2.5">
              <button
                type="button"
                disabled={shareMutation.isPending}
                onClick={() => void handleShareAction()}
                className={buttonClass('primary', 'md')}
              >
                <ShareNetwork className="size-4" aria-hidden />
                {shareMutation.isPending
                  ? '分享中…'
                  : shareTask?.done === 1
                    ? '再次分享给好友'
                    : '分享给好友并记录'}
              </button>
            </div>
            {shareFeedback ? (
              <p className="mt-3 text-micro text-accent">{shareFeedback}</p>
            ) : null}
          </section>
        </div>
      </main>
    </AuthGate>
  );
}
