import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, CalendarCheck, Gift, ShareNetwork } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { sessionKeys } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { ErrorState } from '@/shared/ui/States';
import { claimShare, claimTask, fetchShareInfo, fetchSignState, fetchTasks, signToday } from './api';

export function PointsPage() {
  const queryClient = useQueryClient();
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');
  const sign = useQuery({ queryKey: ['points', 'sign'], queryFn: fetchSignState, staleTime: 30 * 1000, retry: 1 });
  const tasks = useQuery({ queryKey: ['points', 'tasks'], queryFn: fetchTasks, staleTime: 30 * 1000, retry: 1 });
  const share = useQuery({ queryKey: ['points', 'share'], queryFn: fetchShareInfo, staleTime: 5 * 60 * 1000, retry: 1 });

  const refresh = () => {
    void queryClient.invalidateQueries({ queryKey: ['points'] });
    void queryClient.invalidateQueries({ queryKey: sessionKeys.me() });
  };
  const onError = (err: unknown) => setError(err instanceof ApiError ? err.message : '操作失败，请稍后重试');

  const signMutation = useMutation({
    mutationFn: signToday,
    onSuccess: (data) => {
      setNotice(Number(data.score) > 0 ? `签到成功，获得 ${data.score} 积分` : '今天已经签到过了');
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
    mutationFn: claimShare,
    onSuccess: (data) => {
      setNotice(Number(data.score) > 0 ? `分享奖励 +${data.score}` : '今天的分享奖励已经领过了');
      setError('');
      refresh();
    },
    onError,
  });

  return (
    <AuthGate title="登录后查看积分" hint="签到、任务与分享奖励都跟账号绑定。">
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <Link to="/me" className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
          <ArrowLeft className="size-3.5" aria-hidden />
          个人中心
        </Link>
        <p className="mt-3 text-kicker tracking-[0.18em] text-aqua">POINTS</p>
        <h1 className="mt-2 text-3xl font-semibold text-ink-50">积分</h1>

        <section className="mt-7 flex flex-wrap items-center justify-between gap-4 rounded-card border border-ink-700 bg-gradient-to-br from-ink-800 to-ink-900/40 p-6">
          <div>
            <p className="text-kicker text-ink-300">当前积分</p>
            <p className="mt-1 text-4xl font-semibold text-ink-50">{sign.data?.points ?? '—'}</p>
            <p className="mt-1 text-micro text-ink-500">
              {sign.data?.signed ? `今日已签到，签到奖励 ${sign.data.sign_points} 积分` : `签到可得 ${sign.data?.sign_points ?? 0} 积分`}
            </p>
          </div>
          <button
            type="button"
            disabled={signMutation.isPending || Boolean(sign.data?.signed)}
            onClick={() => { setError(''); signMutation.mutate(); }}
            className="inline-flex items-center gap-2 rounded-pill bg-aqua px-5 py-2.5 text-kicker font-semibold text-void disabled:opacity-50"
          >
            <CalendarCheck className="size-4" aria-hidden />
            {sign.data?.signed ? '已签到' : signMutation.isPending ? '签到中…' : '每日签到'}
          </button>
        </section>

        {error ? <p className="mt-4 rounded-control bg-coral/10 px-3 py-2 text-kicker text-coral">{error}</p> : null}
        {notice ? <p className="mt-4 rounded-control bg-aqua/10 px-3 py-2 text-kicker text-aqua-soft">{notice}</p> : null}

        <section className="mt-8">
          <h2 className="flex items-center gap-2 text-title font-semibold text-ink-50">
            <Gift className="size-5 text-gold" aria-hidden />
            今日任务
          </h2>
          {tasks.isError ? <div className="mt-4"><ErrorState message="任务加载失败" onRetry={() => void tasks.refetch()} /></div> : null}
          <div className="mt-4 flex flex-col gap-2">
            {(tasks.data?.list ?? []).map((task) => {
              const claimable = task.done === 1 && task.claimed === 0;
              return (
                <article key={task.key} className="flex flex-wrap items-center gap-4 rounded-card border border-ink-700 bg-ink-900/40 p-4">
                  <div className="min-w-0 flex-1">
                    <p className="text-body font-medium text-ink-50">{task.title}</p>
                    <p className="mt-1 text-micro text-ink-300">
                      {task.progress} / {task.target || '—'} · 奖励 {task.points} 积分
                    </p>
                  </div>
                  <button
                    type="button"
                    disabled={!claimable || taskMutation.isPending}
                    onClick={() => { setError(''); taskMutation.mutate(task.key); }}
                    className="rounded-pill border border-ink-600 px-4 py-2 text-kicker text-ink-100 disabled:opacity-40"
                  >
                    {task.claimed ? '已领取' : claimable ? '领取' : '未完成'}
                  </button>
                </article>
              );
            })}
          </div>
        </section>

        <section className="mt-8 rounded-card border border-ink-700 bg-ink-900/40 p-5">
          <h2 className="flex items-center gap-2 text-title font-semibold text-ink-50">
            <ShareNetwork className="size-5 text-aqua" aria-hidden />
            分享奖励
          </h2>
          <p className="mt-2 text-kicker text-ink-300">
            {share.data?.share_title || '把站点分享给朋友'}，每天首次分享可得积分。
          </p>
          <div className="mt-4 flex flex-wrap gap-2">
            <button
              type="button"
              disabled={shareMutation.isPending}
              onClick={() => { setError(''); shareMutation.mutate(); }}
              className="rounded-pill bg-aqua px-5 py-2.5 text-kicker font-semibold text-void disabled:opacity-50"
            >
              {shareMutation.isPending ? '领取中…' : '领取分享奖励'}
            </button>
            {share.data?.share_url ? (
              <button
                type="button"
                onClick={() => {
                  void navigator.clipboard.writeText(share.data?.share_url ?? '');
                  setNotice('分享链接已复制');
                }}
                className="rounded-pill border border-ink-600 px-5 py-2.5 text-kicker text-ink-100"
              >
                复制分享链接
              </button>
            ) : null}
          </div>
        </section>
      </main>
    </AuthGate>
  );
}
