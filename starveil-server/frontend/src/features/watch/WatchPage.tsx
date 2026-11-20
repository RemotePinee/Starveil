import { useEffect, useMemo, useRef, useState } from 'react';
import { Link, useLocation, useParams } from '@tanstack/react-router';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { ArrowLeft, DeviceMobile, FilmSlate, WarningCircle } from '@phosphor-icons/react';
import { useSession, sessionKeys } from '@/shared/api/auth';
import { ApiError } from '@/shared/api/client';
import { addViewSeconds, saveWatchProgress, unlockEpisode, watchKeys } from '@/shared/api/play';
import { fetchDanmu, sendDanmu, socialKeys } from '@/shared/api/social';
import type { PlaySource } from '@/shared/api/types';
import { vodHref } from '@/shared/lib/format';
import { ErrorState, PageLoading } from '@/shared/ui/States';
import { Player } from './Player';
import { DanmakuLayer } from './DanmakuLayer';
import { DanmakuBar } from './DanmakuBar';
import { EpisodeRail } from './EpisodeRail';
import { UnlockPanel } from './UnlockPanel';
import { CommentsPanel } from './CommentsPanel';
import { toId, usePlayInfo, useResumePoint, useTrySee, useWatchDetail } from './useWatch';

const REPORT_INTERVAL = 15_000;

export function WatchPage() {
  const params = useParams({ from: '/watch/$vodId/$sid/$nid' });
  const vodId = toId(params.vodId);
  const sid = toId(params.sid);
  const nid = toId(params.nid);
  const location = useLocation();

  const detail = useWatchDetail(vodId);
  const play = usePlayInfo(vodId, sid, nid);
  const trySee = useTrySee(vodId, nid);
  const resumeAt = useResumePoint(vodId, sid, nid);
  const session = useSession();
  const queryClient = useQueryClient();

  const timeRef = useRef(0);
  const reportRef = useRef({ wall: 0 });
  const expiredTries = useRef(0);

  const [paywall, setPaywall] = useState(false);
  const [unlockNotice, setUnlockNotice] = useState('');
  const [danmuNotice, setDanmuNotice] = useState('');
  const [fatal, setFatal] = useState('');

  const source: PlaySource | undefined = useMemo(
    () => detail.data?.vod_play_list.find((item) => item.sid === sid) ?? detail.data?.vod_play_list[0],
    [detail.data?.vod_play_list, sid],
  );

  const info = play.data;
  const mediaURL = info?.url ?? '';
  const trialSecs = info?.locked ? info.try_see_seconds : 0;
  const isParseLine = (source?.need_parse ?? 0) === 1;
  // 红果中转 MP4 由 App 的 DataSource 解密；浏览器没有解密器，直接播只会黑屏。
  // 命中后台配置的规则就明确提示，不把加密流塞进 <video>。
  const hongguoPatterns = (source?.player_info?.hongguo_match ?? '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean);
  // 用详情里的原始集地址判断，而不是 playUrl 的签名地址：锁着的集 playUrl 是空的，
  // 拿它判断会漏掉「还没解锁、但本来就是红果源」的情况。
  const episodeURL = source?.urls.find((episode) => episode.nid === nid)?.url ?? '';
  const needsAppDecrypt =
    source?.player_info?.hongguo === '1' &&
    hongguoPatterns.some((pattern) => (episodeURL || mediaURL).includes(pattern));
  // 锁着且完全没有地址（或试看到点）：面板常驻，直到解锁或换集。
  // 红果源在网页端即使解锁也播不了，不弹付费墙，直接给去 App 的提示。
  const paywallOpen =
    (paywall || (Boolean(info?.locked) && !mediaURL)) && !isParseLine && !needsAppDecrypt;

  useEffect(() => {
    const name = detail.data?.vod_name;
    document.title = name ? `${name} · 播放` : '播放 · Starveil';
  }, [detail.data?.vod_name]);

  useEffect(() => {
    expiredTries.current = 0;
    setFatal('');
  }, [mediaURL]);

  // 换集/换线路：清掉上一集的付费墙与提示，否则新的一集会顶着旧面板。
  useEffect(() => {
    setPaywall(false);
    setUnlockNotice('');
  }, [vodId, sid, nid]);

  const report = (position: number, force = false) => {
    if (!session.data || !detail.data) return;
    const now = Date.now();
    const last = reportRef.current;
    if (!force && now - last.wall < REPORT_INTERVAL) return;
    const watched = Math.min(20, Math.max(0, Math.round((now - last.wall) / 1000)));
    reportRef.current = { wall: now };
    void saveWatchProgress({
      vodId,
      sid,
      nid,
      positionSec: position,
      vodName: detail.data.vod_name,
      vodPic: detail.data.vod_pic,
    }).catch(() => undefined);
    if (watched > 0) void addViewSeconds(watched).catch(() => undefined);
  };

  // 离开页面补一次：浏览器不保证异步请求完成，失败就算了，下一集还会覆盖进度。
  const reportRefFn = useRef(report);
  useEffect(() => {
    reportRefFn.current = report;
  });
  useEffect(() => () => reportRefFn.current(timeRef.current, true), []);

  const unlock = useMutation({
    mutationFn: () => unlockEpisode(vodId, nid),
    onSuccess: () => {
      // 解锁响应只带余额与 unlocked 标记，不带签名地址：必须重取 playUrl，
      // 直接 setQueryData 会把 url 覆盖成空串，页面会显示"暂无可用地址"。
      setPaywall(false);
      setUnlockNotice('');
      void play.refetch();
      void queryClient.invalidateQueries({ queryKey: sessionKeys.me() });
      void queryClient.invalidateQueries({ queryKey: watchKeys.trySee(vodId, nid) });
    },
    onError: (error) => {
      if (error instanceof ApiError && error.code === 401) {
        setUnlockNotice('登录已过期，请重新登录');
        return;
      }
      setUnlockNotice(error instanceof ApiError ? error.message : '解锁失败，请稍后重试');
    },
  });

  const danmu = useQuery({
    queryKey: socialKeys.danmu(vodId, sid, nid),
    queryFn: () => fetchDanmu(vodId, sid, nid),
    enabled: vodId > 0 && nid > 0,
    refetchInterval: 10_000,
    staleTime: 0,
    retry: 1,
  });

  const send = useMutation({
    mutationFn: (draft: { text: string; type: number }) =>
      sendDanmu({ vodId, sid, nid, text: draft.text, at: timeRef.current, type: draft.type }),
    onSuccess: () => {
      setDanmuNotice('弹幕已提交，审核通过后可见');
      void queryClient.invalidateQueries({ queryKey: socialKeys.danmu(vodId, sid, nid) });
    },
    onError: (error) => {
      if (error instanceof ApiError && error.code === 401) {
        setDanmuNotice('请先登录再发弹幕');
        return;
      }
      setDanmuNotice(error instanceof ApiError ? error.message : '弹幕发送失败');
    },
  });

  const expired = () => {
    if (expiredTries.current >= 2) {
      setFatal('播放失败，刷新页面后重试。');
      return;
    }
    expiredTries.current += 1;
    void play.refetch();
  };

  if (!vodId || !nid) {
    return (
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <ErrorState message="播放参数不完整" />
      </main>
    );
  }
  if (detail.isLoading) return <PageLoading />;
  if (detail.isError || !detail.data) {
    return (
      <main className="mx-auto w-full max-w-4xl px-page pb-20 pt-28">
        <ErrorState message="影片信息加载失败" onRetry={() => void detail.refetch()} />
      </main>
    );
  }

  const items = danmu.data?.list ?? [];
  const pending = items.filter((item) => item.pending).length;
  const points = session.data?.points ?? session.data?.user_points ?? 0;
  const canPoints = (trySee.data?.can_points ?? 0) === 1;
  const canVip = (trySee.data?.can_vip ?? 0) === 1;
  const redirect = location.pathname;

  return (
    <main className="mx-auto w-full max-w-6xl px-page pb-20 pt-24">
      <a href={vodHref(vodId)} className="inline-flex items-center gap-1 text-micro text-ink-300 transition hover:text-aqua">
        <ArrowLeft className="size-3.5" aria-hidden />
        返回详情
      </a>

      <h1 className="mt-3 text-2xl font-semibold text-ink-50">
        {detail.data.vod_name}
        {source?.urls.find((episode) => episode.nid === nid)?.name ? (
          <span className="ml-2 text-body font-normal text-ink-300">
            {source.urls.find((episode) => episode.nid === nid)?.name}
          </span>
        ) : null}
      </h1>

      <div className="relative mt-4 aspect-video w-full overflow-hidden rounded-card border border-ink-700 bg-void">
        {isParseLine ? (
          <div className="grid size-full place-items-center px-6 text-center">
            <div>
              <FilmSlate className="mx-auto size-8 text-ink-500" aria-hidden />
              <p className="mt-3 text-body text-ink-100">这条线路是第三方解析线路，网页内只支持分享页播放。</p>
              <a
                href={`/play/${vodId}/${source?.sid ?? sid}/${nid}`}
                className="mt-4 inline-flex rounded-pill bg-aqua px-5 py-2 text-kicker font-semibold text-void"
              >
                去分享页播放
              </a>
            </div>
          </div>
        ) : needsAppDecrypt ? (
          <div className="grid size-full place-items-center px-6 text-center">
            <div className="max-w-md">
              <DeviceMobile className="mx-auto size-9 text-aqua" aria-hidden />
              <p className="mt-3 text-title font-semibold text-ink-50">这条线路需要 App 播放</p>
              <p className="mt-2 text-kicker leading-6 text-ink-300">
                红果片源在 App 端解密播放，网页播放器不支持。请打开 Starveil App，搜索片名「
                {detail.data.vod_name}」继续观看。
              </p>
              <p className="mt-4 text-micro text-ink-500">同一账号的收藏与进度在 App 上会接着走。</p>
            </div>
          </div>
        ) : mediaURL && !session.isLoading ? (
          <>
            <Player
              src={mediaURL}
              poster={detail.data.vod_pic}
              title={detail.data.vod_name}
              startAt={resumeAt}
              limitSec={trialSecs}
              onTime={(seconds) => {
                timeRef.current = seconds;
                report(seconds);
              }}
              onPause={(seconds) => {
                timeRef.current = seconds;
                report(seconds, true);
              }}
              onLimit={() => {
                report(timeRef.current, true);
                setPaywall(true);
              }}
              onExpired={expired}
            />
            <DanmakuLayer items={items} timeRef={timeRef} />
          </>
        ) : (
          <div className="grid size-full place-items-center px-6 text-center">
            {play.isLoading || session.isLoading || paywallOpen ? (
              <div className="h-24 w-24 animate-pulse rounded-pill bg-ink-800" />
            ) : (
              <div>
                <WarningCircle className="mx-auto size-8 text-ink-500" aria-hidden />
                <p className="mt-3 text-body text-ink-100">
                  {play.isError ? '播放地址获取失败' : '本集暂无可用地址'}
                </p>
                {!play.isError ? (
                  <button
                    type="button"
                    onClick={() => void play.refetch()}
                    className="mt-4 rounded-pill bg-ink-800 px-4 py-2 text-kicker text-ink-50"
                  >
                    重新获取
                  </button>
                ) : null}
              </div>
            )}
          </div>
        )}

        {fatal ? (
          <p className="absolute inset-x-0 bottom-3 mx-auto w-fit rounded-pill bg-scrim px-4 py-2 text-micro text-coral">
            {fatal}
          </p>
        ) : null}

        {paywallOpen ? (
          <UnlockPanel
            pointsPrice={info?.points_price ?? trySee.data?.points_price ?? 0}
            points={points}
            loggedIn={Boolean(session.data)}
            canPoints={canPoints}
            canVip={canVip}
            busy={unlock.isPending}
            notice={unlockNotice}
            redirect={redirect}
            onUnlock={() => unlock.mutate()}
          />
        ) : null}
      </div>

      {trialSecs > 0 && !paywallOpen && !needsAppDecrypt ? (
        <p className="mt-2 text-micro text-gold">试看剩余 {Math.ceil(trialSecs / 60)} 分钟，到点会暂停并提示解锁。</p>
      ) : null}

      <div className="mt-4">
        <DanmakuBar
          disabled={!session.data}
          pendingCount={pending}
          sending={send.isPending}
          notice={danmuNotice}
          onSend={(text, type) => send.mutate({ text, type })}
        />
      </div>

      {source ? <EpisodeRail vodId={vodId} sources={detail.data.vod_play_list} sid={source.sid} nid={nid} /> : null}

      <CommentsPanel vodId={vodId} />

      <p className="mt-8 text-micro text-ink-500">
        弹幕与评论需审核；播放地址按集签名，过期会自动重取一次。
        <Link to="/me/history" className="ml-1 text-aqua underline-offset-4 hover:underline">
          观看记录
        </Link>
      </p>
    </main>
  );
}
