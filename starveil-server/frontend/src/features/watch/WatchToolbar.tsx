import { useEffect, useRef, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { useMutation } from '@tanstack/react-query';
import { ChatCircle, Check, Heart, ShareNetwork, WarningCircle } from '@phosphor-icons/react';
import { ApiError } from '@/shared/api/client';
import { useFavoriteIds, useFavoriteToggle } from '@/shared/api/favorites';
import { reportLineFailure } from '@/shared/api/play';

type Props = {
  vodId: number;
  sid: number;
  nid: number;
  redirect: string;
  loggedIn: boolean;
  showComments?: boolean;
};

/** 播放器下沿动作条：评论直达、双向收藏、页内线路报错、分享链接反馈。 */
export function WatchToolbar({ vodId, sid, nid, redirect, loggedIn, showComments = true }: Props) {
  const { ids } = useFavoriteIds();
  const favToggle = useFavoriteToggle();
  const favorited = loggedIn && ids.has(vodId);

  const [shareLabel, setShareLabel] = useState<'idle' | 'copied'>('idle');
  const [reportNotice, setReportNotice] = useState('');
  const timersRef = useRef<{ share?: number; report?: number }>({});

  useEffect(() => {
    setReportNotice('');
  }, [vodId, sid, nid]);

  useEffect(
    () => () => {
      if (timersRef.current.share) window.clearTimeout(timersRef.current.share);
      if (timersRef.current.report) window.clearTimeout(timersRef.current.report);
    },
    [],
  );

  const lineFeedback = useMutation({
    mutationFn: () => reportLineFailure(vodId, sid, nid),
    onSuccess: () => {
      setReportNotice('已上报当前线路异常');
      if (timersRef.current.report) window.clearTimeout(timersRef.current.report);
      timersRef.current.report = window.setTimeout(() => setReportNotice(''), 3200);
    },
    onError: (error) => {
      const msg = error instanceof ApiError ? error.message : '上报失败，请稍后重试';
      setReportNotice(msg);
      if (timersRef.current.report) window.clearTimeout(timersRef.current.report);
      timersRef.current.report = window.setTimeout(() => setReportNotice(''), 3200);
    },
  });

  const share = async () => {
    const data = { title: document.title, url: window.location.href };
    if (navigator.share) {
      await navigator.share(data).catch(() => undefined);
      return;
    }
    try {
      await navigator.clipboard?.writeText(window.location.href);
      setShareLabel('copied');
      if (timersRef.current.share) window.clearTimeout(timersRef.current.share);
      timersRef.current.share = window.setTimeout(() => setShareLabel('idle'), 2000);
    } catch {
      // 浏览器禁用剪贴板权限时静默忽略。
    }
  };

  return (
    <div className="flex shrink-0 flex-wrap items-center gap-5 text-sm text-secondary sm:gap-7">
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
          onClick={() => favToggle.mutate({ vodId, nextFavorited: !favorited })}
          disabled={favToggle.isPending}
          className="inline-flex items-center gap-1.5 transition-colors hover:text-primary disabled:opacity-50 aria-pressed:text-danger"
          aria-pressed={favorited}
        >
          <Heart className="size-4" weight={favorited ? 'fill' : 'regular'} aria-hidden />
          {favorited ? '已收藏' : '收藏'}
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

      <button
        type="button"
        disabled={lineFeedback.isPending}
        onClick={() => lineFeedback.mutate()}
        className="inline-flex items-center gap-1.5 transition-colors hover:text-primary disabled:opacity-50"
        title="上报当前线路卡顿或无法播放（不打断播放）"
      >
        <WarningCircle className="size-4" aria-hidden />
        {reportNotice ? <span className="text-micro text-accent">{reportNotice}</span> : '线路报错'}
      </button>

      <button
        type="button"
        onClick={() => void share()}
        className="inline-flex items-center gap-1.5 transition-colors hover:text-primary"
      >
        {shareLabel === 'copied' ? (
          <>
            <Check className="size-4 text-success" aria-hidden />
            <span className="text-success">已复制链接</span>
          </>
        ) : (
          <>
            <ShareNetwork className="size-4" aria-hidden />
            分享
          </>
        )}
      </button>
    </div>
  );
}
