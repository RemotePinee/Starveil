import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useLocation, useNavigate } from '@tanstack/react-router';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { WarningCircle } from '@phosphor-icons/react';
import { useSession, sessionKeys } from '@/shared/api/auth';
import { useSiteName, useStartup } from '@/shared/api/config';
import { ApiError } from '@/shared/api/client';
import { unlockEpisode, watchKeys } from '@/shared/api/play';
import type { PlaySource } from '@/shared/api/types';
import { safeFrameUrl } from '@/shared/lib/format';
import { isShortPlayCategory } from '@/shared/lib/shortplay';
import { useMediaQuery } from '@/shared/lib/useMediaQuery';
import { EmptyState, ErrorState, WatchSkeleton } from '@/shared/ui/States';
import { buttonClass } from '@/shared/ui/Button';
import { Player } from './Player';
import { AutoNextOverlay } from './AutoNextOverlay';
import { EpisodeRail } from './EpisodeRail';
import { WatchInfo } from './WatchInfo';
import { UnlockPanel } from './UnlockPanel';
import { WatchActionBar } from './WatchActionBar';
import { WatchBelow } from './WatchBelow';
import { NeedsApp, ParseUnavailable } from './WatchFallbacks';
import { useWatchDanmu } from './useWatchDanmu';
import {
  usePlayInfo,
  useProgressReporter,
  useReportVodPlay,
  useResumePoint,
  useTrySee,
  useWatchDetail,
} from './useWatch';
import { useWatchParams } from './useWatchParams';
import { buildPlayerStandby, isDetailAutoplayEnabled } from './watchPlayback';
import { findNextEpisode, pickNextPlayableLine } from './watchFailover';
import { clearLocalProgress } from './localProgress';
import { playErrorText, playRetryable } from './playErrors';
import '@/shared/styles/cinema-watch.css';

const AUTO_NEXT_SECONDS = 5;

export function WatchPage() {
  const { vodId, sid, nid } = useWatchParams();
  const navigate = useNavigate();
  const location = useLocation();
  const isWide = useMediaQuery('(min-width: 1351px)', true);

  const detail = useWatchDetail(vodId);
  const play = usePlayInfo(vodId, sid, nid);
  const trySee = useTrySee(vodId, nid);
  const resumeAt = useResumePoint(vodId, sid, nid);
  const reportPlay = useReportVodPlay(vodId, sid, nid);
  const { timeRef, report } = useProgressReporter(vodId, sid, nid, detail.data);
  const session = useSession();
  const startup = useStartup();
  const queryClient = useQueryClient();

  const expiredTries = useRef(0);
  const triedSidsRef = useRef<Set<number>>(new Set());

  const [paywall, setPaywall] = useState(false);
  const [unlockNotice, setUnlockNotice] = useState('');
  const [fatal, setFatal] = useState('');
  const [failoverNotice, setFailoverNotice] = useState('');
  const [nextCountdown, setNextCountdown] = useState<number | null>(null);

  const source: PlaySource | undefined = useMemo(
    () => detail.data?.vod_play_list.find((item) => item.sid === sid) ?? detail.data?.vod_play_list[0],
    [detail.data?.vod_play_list, sid],
  );
  const nextEpisode = useMemo(() => findNextEpisode(source, nid), [source, nid]);

  const info = play.data;
  const mediaURL = info?.url ?? '';
  const trialSecs = info?.locked ? info.try_see_seconds : 0;
  const isParseLine = (source?.need_parse ?? 0) === 1;
  const hongguoPatterns = (source?.player_info?.hongguo_match ?? '')
    .split(',')
    .map((item) => item.trim())
    .filter(Boolean);
  const episodeURL = source?.urls.find((episode) => episode.nid === nid)?.url ?? '';
  const needsAppDecrypt =
    source?.player_info?.hongguo === '1' &&
    hongguoPatterns.some((pattern) => (episodeURL || mediaURL).includes(pattern));
  const shortplayOnly = isShortPlayCategory(detail.data?.type_id, startup.data);
  const needsApp = needsAppDecrypt || shortplayOnly;
  const paywallOpen = (paywall || (Boolean(info?.locked) && !mediaURL)) && !isParseLine && !needsApp;

  const siteName = useSiteName();
  const redirect = location.pathname;

  const { visibleDanmaku, danmuBar, danmuNotice, bindController } = useWatchDanmu({
    vodId,
    sid,
    nid,
    loggedIn: Boolean(session.data),
    redirect,
    active: !isParseLine && !needsApp,
    getCurrentTime: () => timeRef.current,
  });

  useEffect(() => {
    const name = detail.data?.vod_name;
    document.title = name ? `${name} · 播放` : `播放 · ${siteName}`;
  }, [detail.data?.vod_name, siteName]);

  useEffect(() => {
    expiredTries.current = 0;
    setFatal('');
  }, [mediaURL]);

  // 换影片或换集时才清空坏源记录与自动连播状态；同集自动换源保留 triedSidsRef 防止死循环。
  useEffect(() => {
    triedSidsRef.current = new Set();
    setFailoverNotice('');
    setNextCountdown(null);
  }, [vodId, nid]);

  useEffect(() => {
    setPaywall(false);
    setUnlockNotice('');
  }, [vodId, sid, nid]);

  const goNextEpisode = useCallback(() => {
    if (!nextEpisode || !source) return;
    setNextCountdown(null);
    void navigate({
      to: '/watch/$vodId/$sid/$nid',
      params: { vodId: String(vodId), sid: String(source.sid), nid: String(nextEpisode.nid) },
    });
  }, [navigate, nextEpisode, source, vodId]);

  useEffect(() => {
    if (nextCountdown === null) return;
    if (nextCountdown <= 0) {
      goNextEpisode();
      return;
    }
    const timer = window.setTimeout(() => setNextCountdown((v) => (v === null ? null : v - 1)), 1000);
    return () => window.clearTimeout(timer);
  }, [nextCountdown, goNextEpisode]);

  const unlock = useMutation({
    mutationFn: () => unlockEpisode(vodId, nid),
    onSuccess: () => {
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

  const handlePlaybackError = useCallback(() => {
    triedSidsRef.current.add(sid);
    const nextLine = pickNextPlayableLine(play.data?.lines, sid, triedSidsRef.current);
    if (nextLine) {
      triedSidsRef.current.add(nextLine.sid);
      const nextLabel =
        detail.data?.vod_play_list.find((item) => item.sid === nextLine.sid)?.show ||
        nextLine.from ||
        `线路 ${nextLine.sid + 1}`;
      setFailoverNotice(`当前线路异常，已自动切换至「${nextLabel}」`);
      void navigate({
        to: '/watch/$vodId/$sid/$nid',
        params: { vodId: String(vodId), sid: String(nextLine.sid), nid: String(nid) },
        replace: true,
      });
      return;
    }
    if (expiredTries.current >= 2) {
      setFatal('播放失败，可尝试切换其他线路或点击下方“线路报错”。');
      return;
    }
    expiredTries.current += 1;
    void play.refetch();
  }, [navigate, nid, play, sid, vodId]);

  if (!vodId || !nid) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <ErrorState message="播放参数不完整" />
        </div>
      </main>
    );
  }
  if (detail.isLoading) return <WatchSkeleton />;
  if (detail.isError || !detail.data) {
    return (
      <main className="screen-pad">
        <div className="page-shell-narrow">
          <ErrorState message="影片信息加载失败" onRetry={() => void detail.refetch()} />
        </div>
      </main>
    );
  }

  const points = session.data?.points ?? session.data?.user_points ?? 0;
  const canPoints = (trySee.data?.can_points ?? 0) === 1;
  const canVip = (trySee.data?.can_vip ?? 0) === 1;
  const canAd = (trySee.data?.can_ad ?? 0) === 1;
  const sections = startup.data?.detail_sections;
  const commentsOn = sections?.comment !== 0;
  const episode = source?.urls.find((item) => item.nid === nid);
  const detailAutoplay = isDetailAutoplayEnabled(startup.data);
  const standbyInfo = buildPlayerStandby({
    title: detail.data.vod_name,
    episodeTitle: episode?.name,
    sourceLabel: source?.show || source?.from,
    year: detail.data.vod_year,
    area: detail.data.vod_area,
    resumeSec: resumeAt,
  });
  const parseSrc = (() => {
    if (!isParseLine || !source?.parse_url || !episode?.url) return '';
    const target = source.parse_url + (/[&#]/.test(episode.url) ? encodeURIComponent(episode.url) : episode.url);
    return safeFrameUrl(target);
  })();

  const episodeRailNode = source ? (
    <EpisodeRail
      bare
      layout={isWide ? 'side' : 'inline'}
      vodId={vodId}
      vodName={detail.data.vod_name}
      sources={detail.data.vod_play_list}
      sid={source.sid}
      nid={nid}
      relatedVods={detail.data.vod_related}
      blurb={detail.data.vod_blurb}
      score={sections?.score !== 0 ? detail.data.vod_score : undefined}
      meta={[detail.data.vod_year, detail.data.vod_area, detail.data.vod_remarks].filter(Boolean)}
    />
  ) : (
    <EmptyState title="暂无可播放线路" compact />
  );

  return (
    <main className="bg-canvas pt-[4.75rem]">
      <div className="watch-shell pb-20 pt-5">
        <div className="watch-stage">
          <div className="watch-player-card min-w-0">
            <div className="relative aspect-video w-full bg-cinema">
              {isParseLine && parseSrc ? (
                <iframe
                  src={parseSrc}
                  title={`${detail.data.vod_name} 解析播放`}
                  className="size-full"
                  allow="autoplay; fullscreen; encrypted-media; picture-in-picture"
                  allowFullScreen
                  referrerPolicy="origin"
                  sandbox="allow-same-origin allow-scripts allow-forms allow-popups allow-presentation"
                />
              ) : isParseLine ? (
                <ParseUnavailable vodId={vodId} />
              ) : needsApp ? (
                <NeedsApp name={detail.data.vod_name} kind={shortplayOnly ? 'shortplay' : 'hongguo'} />
              ) : mediaURL && !session.isLoading && !startup.isLoading ? (
                <Player
                  key={`${vodId}-${nid}`}
                  src={mediaURL}
                  poster=""
                  title={detail.data.vod_name}
                  autoplay={detailAutoplay}
                  standby={standbyInfo}
                  startAt={resumeAt}
                  limitSec={trialSecs}
                  danmaku={visibleDanmaku}
                  onController={bindController}
                  onTime={(seconds) => {
                    timeRef.current = seconds;
                    report(seconds);
                  }}
                  onPause={(seconds) => {
                    timeRef.current = seconds;
                    report(seconds, true);
                  }}
                  onPlay={reportPlay}
                  onEnded={() => {
                    report(timeRef.current, true);
                    timeRef.current = 0;
                    clearLocalProgress(vodId, nid);
                    if (!paywallOpen && nextEpisode) setNextCountdown(AUTO_NEXT_SECONDS);
                  }}
                  onLimit={() => {
                    report(timeRef.current, true);
                    setPaywall(true);
                  }}
                  onExpired={handlePlaybackError}
                />
              ) : (
                <div className="grid size-full place-items-center px-6 text-center">
                  {play.isLoading || session.isLoading || startup.isLoading || paywallOpen ? (
                    paywallOpen ? null : (
                      <div className="flex flex-col items-center gap-3">
                        <span className="size-10 animate-spin rounded-full border-2 border-primary/20 border-t-accent" />
                        <span className="text-micro tracking-wide text-secondary">正在准备播放…</span>
                      </div>
                    )
                  ) : (
                    <div>
                      <WarningCircle className="mx-auto size-8 text-tertiary" aria-hidden />
                      <p className="mt-3 text-body text-primary">
                        {play.isError ? playErrorText(play.error) : '本集暂无可用地址'}
                      </p>
                      {playRetryable(play.error) ? (
                        <button
                          type="button"
                          onClick={() => void play.refetch()}
                          className={buttonClass('secondary', 'sm', 'mt-4')}
                        >
                          重新获取
                        </button>
                      ) : null}
                    </div>
                  )}
                </div>
              )}

              {nextCountdown !== null && nextEpisode ? (
                <AutoNextOverlay
                  episodeLabel={nextEpisode.name || `第 ${nextEpisode.nid} 集`}
                  secondsLeft={nextCountdown}
                  onPlayNow={goNextEpisode}
                  onCancel={() => setNextCountdown(null)}
                />
              ) : null}

              {failoverNotice && !fatal ? (
                <p role="status" className="absolute inset-x-0 bottom-3 mx-auto w-fit rounded-pill bg-scrim px-4 py-2 text-micro text-onimage backdrop-blur">
                  {failoverNotice}
                </p>
              ) : null}

              {fatal ? (
                <p className="absolute inset-x-0 bottom-3 mx-auto w-fit rounded-pill bg-scrim px-4 py-2 text-micro text-danger backdrop-blur">
                  {fatal}
                </p>
              ) : null}

              {paywallOpen ? (
                <UnlockPanel
                  vodId={vodId}
                  nid={nid}
                  pointsPrice={info?.points_price ?? trySee.data?.points_price ?? 0}
                  points={points}
                  loggedIn={Boolean(session.data)}
                  canPoints={canPoints}
                  canVip={canVip}
                  canAd={canAd}
                  busy={unlock.isPending}
                  notice={unlockNotice}
                  redirect={redirect}
                  onUnlock={() => unlock.mutate()}
                  onAdUnlocked={() => {
                    void play.refetch();
                    void queryClient.invalidateQueries({ queryKey: sessionKeys.me() });
                    void queryClient.invalidateQueries({ queryKey: watchKeys.trySee(vodId, nid) });
                  }}
                />
              ) : null}
            </div>

            <WatchActionBar
              vodId={vodId}
              sid={source?.sid ?? sid}
              nid={nid}
              redirect={redirect}
              loggedIn={Boolean(session.data)}
              showComments={commentsOn}
              danmu={danmuBar}
            />
          </div>

          {isWide ? (
            <aside className="watch-side min-w-0">
              <div className="watch-side-dock">{episodeRailNode}</div>
            </aside>
          ) : null}
        </div>

        {danmuNotice ? (
          <p role="status" className="mt-3 text-micro leading-5 text-tertiary">
            {danmuNotice}
          </p>
        ) : null}

        <WatchInfo
          vodId={vodId}
          data={detail.data}
          source={source}
          episodeName={episode?.name}
          showScore={sections?.score !== 0}
        />

        {!isWide ? <div className="watch-inline mt-6">{episodeRailNode}</div> : null}

        <WatchBelow
          vodId={vodId}
          typeId={detail.data.type_id}
          relatedVods={detail.data.vod_related}
          showRelated={sections?.recommend !== 0}
          showComments={commentsOn}
        />
      </div>
    </main>
  );
}
