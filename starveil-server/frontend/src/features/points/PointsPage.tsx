import { useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, CalendarCheck, Gift, ShareNetwork } from '@phosphor-icons/react';
import { AuthGate } from '@/shared/auth/AuthGate';
import { sessionKeys } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { ErrorState } from '@/shared/ui/States';
import { PageHeader } from '@/shared/ui/PageHeader';
import { buttonClass } from '@/shared/ui/Button';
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
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <Link
            to="/me"
            className="mb-8 inline-flex items-center gap-1.5 text-micro text-secondary transition-colors hover:text-primary"
          >
            <ArrowLeft className="size-3.5" aria-hidden />
            个人中心
          </Link>
          <PageHeader index="Earn" eyebrow="Points" title="积分" lead="签到、任务与分享，积分可以用来解锁单集或兑换会员。" />

          <section className="relative isolate mt-10 overflow-hidden rounded-panel bg-surface p-7 md:p-9">
            <div
              aria-hidden
              className="absolute inset-0 -z-10 bg-[radial-gradient(ellipse_at_82%_10%,var(--color-accent-soft),transparent_54%)]"
            />
            <div className="flex flex-wrap items-end justify-between gap-6">
              <div>
                <p className="eyebrow">Balance</p>
                <p className="mt-4 font-display text-[clamp(52px,8vw,88px)] leading-none text-primary">
                  {sign.data?.points ?? '—'}
                </p>
                <p className="mt-3 text-micro text-secondary">
                  {sign.data?.signed
                    ? `今日已签到，签到奖励 ${sign.data.sign_points} 积分`
                    : `签到可得 ${sign.data?.sign_points ?? 0} 积分`}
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
              <span className="font-mono text-micro text-tertiary">{tasks.data?.list.length ?? 0} TASKS</span>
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
            <div className="mt-5 flex flex-wrap gap-2.5">
              <button
                type="button"
                disabled={shareMutation.isPending}
                onClick={() => {
                  setError('');
                  shareMutation.mutate();
                }}
                className={buttonClass('primary', 'md')}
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
                  className={buttonClass('secondary', 'md')}
                >
                  复制分享链接
                </button>
              ) : null}
            </div>
          </section>
        </div>
      </main>
    </AuthGate>
  );
}
