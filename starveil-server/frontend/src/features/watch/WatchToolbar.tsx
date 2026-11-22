import { Link } from '@tanstack/react-router';
import { useMutation } from '@tanstack/react-query';
import { ChatCircle, Heart, ShareNetwork, WarningCircle } from '@phosphor-icons/react';
import { api } from '@/shared/api/client';

type Props = {
  vodId: number;
  redirect: string;
  loggedIn: boolean;
  showComments?: boolean;
};

/** 播放器下沿只保留 Web 端真实可用的动作：评论、收藏、反馈、分享。 */
export function WatchToolbar({ vodId, redirect, loggedIn, showComments = true }: Props) {
  const favorite = useMutation({
    mutationFn: () => api.post<null>('v1.user/ulog', { id: vodId }),
  });

  const share = async () => {
    const data = { title: document.title, url: window.location.href };
    if (navigator.share) {
      await navigator.share(data).catch(() => undefined);
      return;
    }
    await navigator.clipboard?.writeText(window.location.href).catch(() => undefined);
  };

  return (
    <div className="flex shrink-0 items-center gap-7 text-sm text-secondary">
      {showComments ? (
        <button
          type="button"
          onClick={() => document.getElementById('comments')?.scrollIntoView({ behavior: 'smooth' })}
          className="inline-flex items-center gap-1.5 transition-colors hover:text-primary"
        >
          <ChatCircle className="size-4" aria-hidden />
          评论
        </button>
      ) : null}
      {loggedIn ? (
        <button
          type="button"
          onClick={() => favorite.mutate()}
          disabled={favorite.isPending}
          className="inline-flex items-center gap-1.5 transition-colors hover:text-primary disabled:opacity-50 aria-pressed:text-danger"
          aria-pressed={favorite.isSuccess}
        >
          <Heart className="size-4" weight={favorite.isSuccess ? 'fill' : 'regular'} aria-hidden />
          {favorite.isSuccess ? '已收藏' : '收藏'}
        </button>
      ) : (
        <Link
          to="/login"
          search={{ redirect }}
          className="inline-flex items-center gap-1.5 transition-colors hover:text-primary"
        >
          <Heart className="size-4" aria-hidden />
          收藏
        </Link>
      )}
      <Link
        to={loggedIn ? '/me/feedback' : '/login'}
        search={loggedIn ? undefined : { redirect }}
        className="inline-flex items-center gap-1.5 transition-colors hover:text-primary"
      >
        <WarningCircle className="size-4" aria-hidden />
        报错
      </Link>
      <button
        type="button"
        onClick={() => void share()}
        className="inline-flex items-center gap-1.5 transition-colors hover:text-primary"
      >
        <ShareNetwork className="size-4" aria-hidden />
        分享
      </button>
    </div>
  );
}
